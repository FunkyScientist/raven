// Package discord sends alerts through Discord webhooks.
package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/core/render"
	"github.com/FunkyScientist/raven/internal/providers"
)

const maxUpload = 10 << 20

type Config struct {
	Username  string `json:"username,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

type Secret struct {
	WebhookURL string `json:"webhook_url"`
}

type Target struct {
	MentionRoleID string `json:"mention_role_id,omitempty"`
	Username      string `json:"username,omitempty"`
}

type Provider struct {
	HTTP *http.Client
}

func New() *Provider { return &Provider{HTTP: &http.Client{Timeout: 20 * time.Second}} }

func (*Provider) Kind() core.Kind { return core.Discord }

var webhookRE = regexp.MustCompile(`^https://(?:ptb\.|canary\.)?(?:discord\.com|discordapp\.com)/api(?:/v\d+)?/webhooks/\d+/[\w-]+$`)

func (*Provider) ValidateConfig(cfg, secret json.RawMessage) error {
	var s Secret
	if err := json.Unmarshal(secret, &s); err != nil {
		return errors.New("invalid secret")
	}
	if !webhookRE.MatchString(strings.TrimSpace(s.WebhookURL)) {
		return errors.New("that doesn't look like a Discord webhook URL (https://discord.com/api/webhooks/…)")
	}
	var c Config
	if len(cfg) > 0 {
		if err := json.Unmarshal(cfg, &c); err != nil {
			return errors.New("invalid config")
		}
	}
	return nil
}

func (*Provider) ValidateTarget(t json.RawMessage) error {
	var tg Target
	if len(t) == 0 {
		return nil
	}
	if err := json.Unmarshal(t, &tg); err != nil {
		return errors.New("invalid target")
	}
	if tg.MentionRoleID != "" {
		if _, err := strconv.ParseUint(tg.MentionRoleID, 10, 64); err != nil {
			return errors.New("role ID must be a number")
		}
	}
	return nil
}

func secretOf(c *core.Connection) (Secret, error) {
	var s Secret
	if err := json.Unmarshal(c.Secret, &s); err != nil || s.WebhookURL == "" {
		return s, providers.Errorf(providers.ErrAuth, "webhook URL is missing")
	}
	return s, nil
}

func (p *Provider) HealthCheck(ctx context.Context, c *core.Connection) error {
	s, err := secretOf(c)
	if err != nil {
		return err
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", s.WebhookURL, nil)
	res, err := p.HTTP.Do(req)
	if err != nil {
		return providers.Wrap(providers.ErrConnectionDown, fmt.Errorf("can't reach Discord: %w", err))
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return classify(res, "webhook check")
}

func classify(res *http.Response, what string) error {
	switch {
	case res.StatusCode < 300:
		return nil
	case res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 404:
		return providers.Errorf(providers.ErrAuth, "%s: webhook was deleted or is invalid (%d)", what, res.StatusCode)
	case res.StatusCode == 429:
		after := retryAfter(res)
		return providers.RateLimited(after, fmt.Errorf("%s: rate limited by Discord", what))
	case res.StatusCode >= 500:
		return providers.Errorf(providers.ErrTransient, "%s: Discord returned %d", what, res.StatusCode)
	default:
		return providers.Errorf(providers.ErrPermanent, "%s: Discord returned %d", what, res.StatusCode)
	}
}

func retryAfter(res *http.Response) time.Duration {
	if v := res.Header.Get("Retry-After"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return time.Duration(f * float64(time.Second))
		}
	}
	if v := res.Header.Get("X-RateLimit-Reset-After"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return time.Duration(f * float64(time.Second))
		}
	}
	return 2 * time.Second
}

type embed struct {
	Title       string       `json:"title,omitempty"`
	Description string       `json:"description,omitempty"`
	Color       int          `json:"color"`
	Fields      []embedField `json:"fields,omitempty"`
	Footer      *embedFooter `json:"footer,omitempty"`
	Timestamp   string       `json:"timestamp,omitempty"`
}

type embedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type embedFooter struct {
	Text string `json:"text"`
}

type payload struct {
	Content         string         `json:"content,omitempty"`
	Username        string         `json:"username,omitempty"`
	AvatarURL       string         `json:"avatar_url,omitempty"`
	Embeds          []embed        `json:"embeds"`
	AllowedMentions map[string]any `json:"allowed_mentions"`
	Attachments     []attachMeta   `json:"attachments,omitempty"`
}

type attachMeta struct {
	ID       int    `json:"id"`
	Filename string `json:"filename"`
}

var tagRE = regexp.MustCompile(`<[^>]+>`)

func body(m *core.Message) string {
	b := m.Body
	if m.Format == core.HTML {
		b = strings.TrimSpace(tagRE.ReplaceAllString(strings.ReplaceAll(b, "<br>", "\n"), ""))
	}
	return b
}

func build(c *core.Connection, d *core.Destination, m *core.Message) payload {
	var cfg Config
	var tg Target
	_ = json.Unmarshal(c.Config, &cfg)
	_ = json.Unmarshal(d.Target, &tg)

	title := render.Title(m)
	if m.IsTest {
		title = "[test] " + title
	}
	e := embed{
		Title:       render.Truncate(render.Emoji(m.Level)+" "+title, 256),
		Description: render.Truncate(body(m), 4096),
		Color:       render.Color(m.Level),
		Footer:      &embedFooter{Text: render.Footer(m)},
		Timestamp:   m.CreatedAt.UTC().Format(time.RFC3339),
	}
	if m.IsDigest {
		e.Title = render.Truncate(title, 256)
	}
	for i, kv := range render.Fields(m) {
		if i == 25 {
			break
		}
		e.Fields = append(e.Fields, embedField{Name: render.Truncate(kv.Key, 256), Value: render.Truncate(kv.Value, 1024), Inline: len(kv.Value) < 40})
	}
	if len(m.Tags) > 0 && len(e.Fields) < 25 {
		e.Fields = append(e.Fields, embedField{Name: "tags", Value: render.Truncate(strings.Join(m.Tags, ", "), 1024), Inline: true})
	}
	p := payload{
		Username:        firstNonEmpty(tg.Username, cfg.Username, "Raven"),
		AvatarURL:       cfg.AvatarURL,
		Embeds:          []embed{e},
		AllowedMentions: map[string]any{"parse": []string{}},
	}
	if tg.MentionRoleID != "" {
		p.Content = "<@&" + tg.MentionRoleID + ">"
		p.AllowedMentions["roles"] = []string{tg.MentionRoleID}
	}
	return p
}

func (p *Provider) Send(ctx context.Context, c *core.Connection, d *core.Destination, m *core.Message) (providers.SendResult, error) {
	s, err := secretOf(c)
	if err != nil {
		return providers.SendResult{}, err
	}
	pl := build(c, d, m)

	var files []core.Attachment
	var skipped []string
	var total int64
	for _, a := range m.Attachments {
		if a.Path == "" {
			continue
		}
		if a.Size > maxUpload || total+a.Size > maxUpload {
			skipped = append(skipped, fmt.Sprintf("📎 %s (%s) omitted: too large for Discord", a.Filename, sizeStr(a.Size)))
			continue
		}
		total += a.Size
		files = append(files, a)
	}
	if len(skipped) > 0 {
		pl.Embeds[0].Description = render.Truncate(pl.Embeds[0].Description+"\n\n"+strings.Join(skipped, "\n"), 4096)
	}

	u, _ := url.Parse(s.WebhookURL)
	q := u.Query()
	q.Set("wait", "true")
	u.RawQuery = q.Encode()

	var reqBody io.Reader
	contentType := "application/json"
	if len(files) == 0 {
		b, _ := json.Marshal(pl)
		reqBody = bytes.NewReader(b)
	} else {
		for i, f := range files {
			pl.Attachments = append(pl.Attachments, attachMeta{ID: i, Filename: f.Filename})
		}
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		b, _ := json.Marshal(pl)
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="payload_json"`)
		h.Set("Content-Type", "application/json")
		pw, _ := mw.CreatePart(h)
		_, _ = pw.Write(b)
		for i, f := range files {
			data, err := f.Read()
			if err != nil {
				return providers.SendResult{}, providers.Errorf(providers.ErrPermanent, "read attachment %s: %v", f.Filename, err)
			}
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="files[%d]"; filename=%q`, i, f.Filename))
			h.Set("Content-Type", f.ContentType)
			fw, _ := mw.CreatePart(h)
			_, _ = fw.Write(data)
		}
		_ = mw.Close()
		reqBody = &buf
		contentType = mw.FormDataContentType()
	}

	req, _ := http.NewRequestWithContext(ctx, "POST", u.String(), reqBody)
	req.Header.Set("Content-Type", contentType)
	res, err := p.HTTP.Do(req)
	if err != nil {
		return providers.SendResult{}, providers.Wrap(providers.ErrTransient, fmt.Errorf("send to Discord: %w", err))
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err := classify(res, "send"); err != nil {
		if res.StatusCode == 400 {
			return providers.SendResult{}, providers.Errorf(providers.ErrPermanent, "Discord rejected the message: %s", strings.TrimSpace(string(raw)))
		}
		return providers.SendResult{}, err
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &out)
	res2 := providers.SendResult{ProviderMessageID: out.ID}
	if len(skipped) > 0 {
		res2.Note = strings.Join(skipped, "; ")
	}
	return res2, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func sizeStr(n int64) string {
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}
