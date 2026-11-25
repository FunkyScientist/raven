// Package raven is a tiny client for the Raven alert API.
//
// It has no dependencies and never panics. Calls time out after 3 seconds by
// default and retry once on network errors with the same Idempotency-Key, so a
// retry never creates a duplicate alert.
//
//	rv := raven.New(os.Getenv("RAVEN_URL"), os.Getenv("RAVEN_KEY"))
//	rv.Critical(ctx, "Payment sync failed", "Stripe webhook 500 x3",
//		raven.Tags("payments"), raven.Meta("orderId", id), raven.Dedupe("stripe-sync"))
//
//	rv.Go(raven.Warning, "Disk 85%", "db-1 /var at 85%") // fire and forget
package raven

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Level string

const (
	Info     Level = "info"
	Warning  Level = "warning"
	Critical Level = "critical"
)

type Attachment struct {
	Filename      string `json:"filename,omitempty"`
	ContentType   string `json:"contentType,omitempty"`
	ContentBase64 string `json:"contentBase64,omitempty"`
	URL           string `json:"url,omitempty"`
}

// Alert is the request body for POST /v1/alerts.
type Alert struct {
	Level        Level          `json:"level,omitempty"`
	Subject      string         `json:"subject,omitempty"`
	Message      string         `json:"message"`
	Format       string         `json:"format,omitempty"` // text | markdown | html
	Tags         []string       `json:"tags,omitempty"`
	Channels     []string       `json:"channels,omitempty"`     // email | discord | whatsapp
	Destinations []string       `json:"destinations,omitempty"` // destination slugs
	Attachments  []Attachment   `json:"attachments,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
	DedupeKey    string         `json:"dedupeKey,omitempty"`
	ExpiresIn    string         `json:"expiresIn,omitempty"` // e.g. "2h", "1d"
}

type Delivery struct {
	ID          string `json:"id"`
	Destination string `json:"destination"`
	Channel     string `json:"channel"`
	Status      string `json:"status"`
	Note        string `json:"note,omitempty"`
}

type Result struct {
	AlertID      string     `json:"alertId"`
	Deduplicated bool       `json:"deduplicated"`
	Count        int        `json:"count,omitempty"`
	Deliveries   []Delivery `json:"deliveries,omitempty"`
}

// Error is returned for non-2xx responses.
type Error struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string { return fmt.Sprintf("raven: %d %s: %s", e.Status, e.Code, e.Message) }

type Client struct {
	url    string
	key    string
	http   *http.Client
	logger *slog.Logger
}

type ClientOption func(*Client)

// WithTimeout sets the per-request timeout (default 3s).
func WithTimeout(d time.Duration) ClientOption { return func(c *Client) { c.http.Timeout = d } }

// WithHTTPClient replaces the HTTP client.
func WithHTTPClient(h *http.Client) ClientOption { return func(c *Client) { c.http = h } }

// WithLogger sets the logger used by Go() (default slog.Default()).
func WithLogger(l *slog.Logger) ClientOption { return func(c *Client) { c.logger = l } }

func New(url, key string, opts ...ClientOption) *Client {
	c := &Client{url: strings.TrimRight(url, "/"), key: key, http: &http.Client{Timeout: 3 * time.Second}, logger: slog.Default()}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Option tweaks an alert built by Info/Warning/Critical/Send.
type Option func(*Alert)

func Tags(t ...string) Option         { return func(a *Alert) { a.Tags = append(a.Tags, t...) } }
func Channels(ch ...string) Option    { return func(a *Alert) { a.Channels = append(a.Channels, ch...) } }
func Destinations(d ...string) Option { return func(a *Alert) { a.Destinations = append(a.Destinations, d...) } }
func Dedupe(key string) Option        { return func(a *Alert) { a.DedupeKey = key } }
func ExpiresIn(d string) Option       { return func(a *Alert) { a.ExpiresIn = d } }
func Markdown() Option                { return func(a *Alert) { a.Format = "markdown" } }
func HTML() Option                    { return func(a *Alert) { a.Format = "html" } }

// Meta adds a metadata field (shown as a key/value row in every channel).
func Meta(key string, value any) Option {
	return func(a *Alert) {
		if a.Metadata == nil {
			a.Metadata = map[string]any{}
		}
		a.Metadata[key] = value
	}
}

// File attaches in-memory bytes.
func File(name, contentType string, data []byte) Option {
	return func(a *Alert) {
		a.Attachments = append(a.Attachments, Attachment{Filename: name, ContentType: contentType, ContentBase64: base64.StdEncoding.EncodeToString(data)})
	}
}

// FileURL attaches a file Raven downloads itself.
func FileURL(url, name string) Option {
	return func(a *Alert) { a.Attachments = append(a.Attachments, Attachment{URL: url, Filename: name}) }
}

func (c *Client) Info(ctx context.Context, subject, message string, opts ...Option) (*Result, error) {
	return c.Send(ctx, Info, subject, message, opts...)
}

func (c *Client) Warning(ctx context.Context, subject, message string, opts ...Option) (*Result, error) {
	return c.Send(ctx, Warning, subject, message, opts...)
}

func (c *Client) Critical(ctx context.Context, subject, message string, opts ...Option) (*Result, error) {
	return c.Send(ctx, Critical, subject, message, opts...)
}

func (c *Client) Send(ctx context.Context, level Level, subject, message string, opts ...Option) (*Result, error) {
	a := Alert{Level: level, Subject: subject, Message: message}
	for _, o := range opts {
		o(&a)
	}
	return c.Alert(ctx, a)
}

// Go sends in the background and logs failures. It never blocks the caller.
func (c *Client) Go(level Level, subject, message string, opts ...Option) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*c.http.Timeout+time.Second)
		defer cancel()
		if _, err := c.Send(ctx, level, subject, message, opts...); err != nil {
			c.logger.Warn("raven alert failed", "subject", subject, "err", err)
		}
	}()
}

// Alert sends a fully specified alert.
func (c *Client) Alert(ctx context.Context, a Alert) (*Result, error) {
	body, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	idem := newKey()
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		var res Result
		err := c.do(ctx, "POST", "/v1/alerts", body, idem, &res)
		if err == nil {
			return &res, nil
		}
		lastErr = err
		var ae *Error
		if errors.As(err, &ae) || ctx.Err() != nil {
			return nil, err // HTTP errors aren't retried; network errors are, once
		}
	}
	return nil, lastErr
}

type DestinationInfo struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Channel   string `json:"channel"`
	Provider  string `json:"provider"`
	IsDefault bool   `json:"isDefault"`
	MinLevel  string `json:"minLevel"`
	Status    string `json:"status"`
	Available bool   `json:"available"`
}

// Destinations lists what this key's project can send to.
func (c *Client) Destinations(ctx context.Context) ([]DestinationInfo, error) {
	var out struct {
		Destinations []DestinationInfo `json:"destinations"`
	}
	if err := c.do(ctx, "GET", "/v1/destinations", nil, "", &out); err != nil {
		return nil, err
	}
	return out.Destinations, nil
}

// Ping checks the key.
func (c *Client) Ping(ctx context.Context) error {
	return c.do(ctx, "GET", "/v1/ping", nil, "", nil)
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, idem string, out any) error {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("User-Agent", "raven-go")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idem != "" {
		req.Header.Set("Idempotency-Key", idem)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		var p struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(raw, &p)
		e := &Error{Status: res.StatusCode, Code: p.Code, Message: p.Detail}
		if v := res.Header.Get("Retry-After"); v != "" {
			if s, err := time.ParseDuration(v + "s"); err == nil {
				e.RetryAfter = s
			}
		}
		return e
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func newKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
