// Package graph sends alerts by email through Microsoft Graph (app-only auth).
package graph

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/core/render"
	"github.com/FunkyScientist/raven/internal/providers"
	"github.com/FunkyScientist/raven/internal/providers/email"
)

const (
	inlineLimit = 3 << 20  // total inline attachment bytes
	uploadLimit = 25 << 20 // per attachment via upload session
	chunkSize   = 3 << 20  // must be a multiple of 320 KiB
)

type Config struct {
	TenantID        string `json:"tenant_id"`
	ClientID        string `json:"client_id"`
	Sender          string `json:"sender"`
	SaveToSentItems bool   `json:"save_to_sent_items"`
}

type Secret struct {
	ClientSecret string `json:"client_secret"`
}

type Provider struct {
	HTTP      *http.Client
	GraphURL  string // override for tests
	LoginURL  string // override for tests
	mu        sync.Mutex
	tokenSrcs map[string]oauth2.TokenSource
}

func New() *Provider {
	return &Provider{
		HTTP:      &http.Client{Timeout: 60 * time.Second},
		GraphURL:  "https://graph.microsoft.com/v1.0",
		LoginURL:  "https://login.microsoftonline.com",
		tokenSrcs: map[string]oauth2.TokenSource{},
	}
}

func (*Provider) Kind() core.Kind { return core.Graph }

var guidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func parse(cfg, secret json.RawMessage) (Config, Secret, error) {
	var c Config
	var s Secret
	if err := json.Unmarshal(cfg, &c); err != nil {
		return c, s, errors.New("invalid config")
	}
	if len(secret) > 0 {
		_ = json.Unmarshal(secret, &s)
	}
	c.TenantID, c.ClientID, c.Sender = strings.TrimSpace(c.TenantID), strings.TrimSpace(c.ClientID), strings.TrimSpace(c.Sender)
	return c, s, nil
}

func (*Provider) ValidateConfig(cfg, secret json.RawMessage) error {
	c, s, err := parse(cfg, secret)
	if err != nil {
		return err
	}
	if c.TenantID == "" || (!guidRE.MatchString(c.TenantID) && !strings.Contains(c.TenantID, ".")) {
		return errors.New("tenant ID should be a GUID or a domain like contoso.onmicrosoft.com")
	}
	if !guidRE.MatchString(c.ClientID) {
		return errors.New("client ID should be a GUID")
	}
	if _, err := mail.ParseAddress(c.Sender); err != nil && !guidRE.MatchString(c.Sender) {
		return errors.New("send-as should be a mailbox address or user ID")
	}
	if s.ClientSecret == "" {
		return errors.New("client secret is required")
	}
	return nil
}

func (*Provider) ValidateTarget(t json.RawMessage) error { return email.ValidateTarget(t) }

func (p *Provider) ccConfig(c Config, s Secret) *clientcredentials.Config {
	return &clientcredentials.Config{
		ClientID:     c.ClientID,
		ClientSecret: s.ClientSecret,
		TokenURL:     fmt.Sprintf("%s/%s/oauth2/v2.0/token", p.LoginURL, url.PathEscape(c.TenantID)),
		Scopes:       []string{"https://graph.microsoft.com/.default"},
	}
}

// tokenSource caches a token source per credential set.
func (p *Provider) tokenSource(c Config, s Secret) oauth2.TokenSource {
	h := sha256.Sum256([]byte(c.TenantID + "|" + c.ClientID + "|" + s.ClientSecret))
	key := hex.EncodeToString(h[:])
	p.mu.Lock()
	defer p.mu.Unlock()
	if ts, ok := p.tokenSrcs[key]; ok {
		return ts
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, p.HTTP)
	ts := oauth2.ReuseTokenSource(nil, p.ccConfig(c, s).TokenSource(ctx))
	p.tokenSrcs[key] = ts
	return ts
}

func tokenErr(err error) error {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		desc := re.ErrorDescription
		if desc == "" {
			desc = re.ErrorCode
		}
		if desc == "" {
			desc = strings.TrimSpace(string(re.Body))
		}
		if i := strings.Index(desc, "\r\n"); i > 0 {
			desc = desc[:i]
		}
		if re.Response != nil && re.Response.StatusCode >= 500 {
			return providers.Errorf(providers.ErrTransient, "Microsoft sign-in failed: %s", desc)
		}
		return providers.Errorf(providers.ErrAuth, "Microsoft sign-in failed: %s", desc)
	}
	return providers.Wrap(providers.ErrConnectionDown, fmt.Errorf("can't reach Microsoft sign-in: %w", err))
}

// HealthCheck forces a fresh token.
func (p *Provider) HealthCheck(ctx context.Context, conn *core.Connection) error {
	c, s, err := parse(conn.Config, conn.Secret)
	if err != nil {
		return providers.Wrap(providers.ErrPermanent, err)
	}
	cctx := context.WithValue(ctx, oauth2.HTTPClient, p.HTTP)
	if _, err := p.ccConfig(c, s).Token(cctx); err != nil {
		return tokenErr(err)
	}
	return nil
}

type recipient struct {
	EmailAddress struct {
		Address string `json:"address"`
	} `json:"emailAddress"`
}

func recipients(list []string) []recipient {
	out := make([]recipient, 0, len(list))
	for _, a := range list {
		var r recipient
		r.EmailAddress.Address = strings.TrimSpace(a)
		out = append(out, r)
	}
	return out
}

type fileAttachment struct {
	ODataType    string `json:"@odata.type"`
	Name         string `json:"name"`
	ContentType  string `json:"contentType"`
	ContentBytes string `json:"contentBytes"`
}

type message struct {
	Subject       string           `json:"subject"`
	Importance    string           `json:"importance,omitempty"`
	Body          map[string]any   `json:"body"`
	ToRecipients  []recipient      `json:"toRecipients"`
	CcRecipients  []recipient      `json:"ccRecipients,omitempty"`
	BccRecipients []recipient      `json:"bccRecipients,omitempty"`
	Attachments   []fileAttachment `json:"attachments,omitempty"`
}

func (p *Provider) Send(ctx context.Context, conn *core.Connection, d *core.Destination, m *core.Message) (providers.SendResult, error) {
	c, s, err := parse(conn.Config, conn.Secret)
	if err != nil {
		return providers.SendResult{}, providers.Wrap(providers.ErrPermanent, err)
	}
	t, err := email.ParseTarget(d.Target)
	if err != nil {
		return providers.SendResult{}, providers.Wrap(providers.ErrPermanent, err)
	}
	tok, err := p.tokenSource(c, s).Token()
	if err != nil {
		return providers.SendResult{}, tokenErr(err)
	}

	var notes []string
	var inline []core.Attachment
	var large []core.Attachment
	var inlineTotal int64
	for _, a := range m.Attachments {
		switch {
		case a.Path == "":
			notes = append(notes, fmt.Sprintf("📎 %s was removed by retention", a.Filename))
		case a.Size > uploadLimit:
			notes = append(notes, fmt.Sprintf("📎 %s (%.1f MB) omitted: too large for email", a.Filename, float64(a.Size)/(1<<20)))
		case inlineTotal+a.Size <= inlineLimit:
			inlineTotal += a.Size
			inline = append(inline, a)
		default:
			large = append(large, a)
		}
	}

	msg := message{
		Subject:       render.EmailSubject(m),
		Body:          map[string]any{"contentType": "HTML", "content": render.EmailHTML(m, notes...)},
		ToRecipients:  recipients(t.To),
		CcRecipients:  recipients(t.Cc),
		BccRecipients: recipients(t.Bcc),
	}
	if m.Level == core.Critical {
		msg.Importance = "high"
	}
	for _, a := range inline {
		data, err := a.Read()
		if err != nil {
			return providers.SendResult{}, providers.Errorf(providers.ErrPermanent, "read attachment %s: %v", a.Filename, err)
		}
		msg.Attachments = append(msg.Attachments, fileAttachment{"#microsoft.graph.fileAttachment", a.Filename, a.ContentType, base64.StdEncoding.EncodeToString(data)})
	}

	user := url.PathEscape(c.Sender)
	if len(large) == 0 {
		body := map[string]any{"message": msg, "saveToSentItems": c.SaveToSentItems}
		if _, err := p.call(ctx, tok, "POST", "/users/"+user+"/sendMail", body, nil); err != nil {
			return providers.SendResult{}, err
		}
		return providers.SendResult{Note: strings.Join(notes, "; ")}, nil
	}

	// Large attachments: draft → upload sessions → send.
	var draft struct {
		ID string `json:"id"`
	}
	if _, err := p.call(ctx, tok, "POST", "/users/"+user+"/messages", msg, &draft); err != nil {
		return providers.SendResult{}, err
	}
	for _, a := range large {
		if err := p.upload(ctx, tok, user, draft.ID, a); err != nil {
			_, _ = p.call(ctx, tok, "DELETE", "/users/"+user+"/messages/"+draft.ID, nil, nil)
			return providers.SendResult{}, err
		}
	}
	if _, err := p.call(ctx, tok, "POST", "/users/"+user+"/messages/"+draft.ID+"/send", nil, nil); err != nil {
		return providers.SendResult{}, err
	}
	return providers.SendResult{ProviderMessageID: draft.ID, Note: strings.Join(notes, "; ")}, nil
}

func (p *Provider) upload(ctx context.Context, tok *oauth2.Token, user, msgID string, a core.Attachment) error {
	var sess struct {
		UploadURL string `json:"uploadUrl"`
	}
	body := map[string]any{"AttachmentItem": map[string]any{"attachmentType": "file", "name": a.Filename, "size": a.Size, "contentType": a.ContentType}}
	if _, err := p.call(ctx, tok, "POST", "/users/"+user+"/messages/"+msgID+"/attachments/createUploadSession", body, &sess); err != nil {
		return err
	}
	data, err := a.Read()
	if err != nil {
		return providers.Errorf(providers.ErrPermanent, "read attachment %s: %v", a.Filename, err)
	}
	for off := 0; off < len(data); off += chunkSize {
		end := min(off+chunkSize, len(data))
		req, _ := http.NewRequestWithContext(ctx, "PUT", sess.UploadURL, bytes.NewReader(data[off:end]))
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", off, end-1, len(data)))
		req.ContentLength = int64(end - off)
		res, err := p.HTTP.Do(req)
		if err != nil {
			return providers.Wrap(providers.ErrTransient, fmt.Errorf("upload %s: %w", a.Filename, err))
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
		res.Body.Close()
		if res.StatusCode >= 300 {
			return classify(res, raw, "upload "+a.Filename)
		}
	}
	return nil
}

// call performs an authenticated Graph request.
func (p *Provider) call(ctx context.Context, tok *oauth2.Token, method, path string, in, out any) (*http.Response, error) {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(ctx, method, p.GraphURL+path, body)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := p.HTTP.Do(req)
	if err != nil {
		return nil, providers.Wrap(providers.ErrTransient, fmt.Errorf("Graph request failed: %w", err))
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return res, classify(res, raw, method+" "+strings.SplitN(path, "/", 4)[len(strings.SplitN(path, "/", 4))-1])
	}
	if out != nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, out)
	}
	return res, nil
}

func classify(res *http.Response, raw []byte, what string) error {
	var ge struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &ge)
	detail := ge.Error.Message
	if detail == "" {
		detail = http.StatusText(res.StatusCode)
	}
	if ge.Error.Code != "" {
		detail = ge.Error.Code + ": " + detail
	}
	err := fmt.Errorf("Graph %d: %s", res.StatusCode, detail)
	switch {
	case res.StatusCode == 401 || res.StatusCode == 403:
		return providers.Wrap(providers.ErrAuth, err)
	case res.StatusCode == 429 || res.StatusCode == 503:
		after := 10 * time.Second
		if v, e := strconv.Atoi(res.Header.Get("Retry-After")); e == nil {
			after = time.Duration(v) * time.Second
		}
		return providers.RateLimited(after, err)
	case res.StatusCode >= 500:
		return providers.Wrap(providers.ErrTransient, err)
	default:
		return providers.Wrap(providers.ErrPermanent, err)
	}
}
