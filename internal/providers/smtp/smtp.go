// Package smtp sends alerts by email over SMTP.
package smtp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"strings"
	"time"

	gomail "github.com/wneessen/go-mail"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/core/render"
	"github.com/FunkyScientist/raven/internal/providers"
	"github.com/FunkyScientist/raven/internal/providers/email"
)

const maxTotal = 25 << 20

type Config struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Security    string `json:"security"` // starttls | tls | none
	FromAddress string `json:"from_address"`
	FromName    string `json:"from_name"`
	Username    string `json:"username"`
}

type Secret struct {
	Password string `json:"password"`
}

type Provider struct{}

func New() *Provider { return &Provider{} }

func (*Provider) Kind() core.Kind { return core.SMTP }

func parse(cfg, secret json.RawMessage) (Config, Secret, error) {
	var c Config
	var s Secret
	if err := json.Unmarshal(cfg, &c); err != nil {
		return c, s, errors.New("invalid config")
	}
	if len(secret) > 0 {
		_ = json.Unmarshal(secret, &s)
	}
	if c.Security == "" {
		c.Security = "starttls"
	}
	if c.Port == 0 {
		switch c.Security {
		case "tls":
			c.Port = 465
		case "none":
			c.Port = 25
		default:
			c.Port = 587
		}
	}
	return c, s, nil
}

func (*Provider) ValidateConfig(cfg, secret json.RawMessage) error {
	c, s, err := parse(cfg, secret)
	if err != nil {
		return err
	}
	if strings.TrimSpace(c.Host) == "" {
		return errors.New("host is required")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	if c.Security != "starttls" && c.Security != "tls" && c.Security != "none" {
		return errors.New("security must be starttls, tls or none")
	}
	if _, err := mail.ParseAddress(c.FromAddress); err != nil {
		return errors.New("from address is not a valid email")
	}
	if c.Username != "" && s.Password == "" {
		return errors.New("password is required when a username is set")
	}
	return nil
}

func (*Provider) ValidateTarget(t json.RawMessage) error { return email.ValidateTarget(t) }

func client(c Config, s Secret) (*gomail.Client, error) {
	opts := []gomail.Option{gomail.WithPort(c.Port), gomail.WithTimeout(20 * time.Second)}
	switch c.Security {
	case "tls":
		opts = append(opts, gomail.WithSSL())
	case "none":
		opts = append(opts, gomail.WithTLSPolicy(gomail.NoTLS))
	default:
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSMandatory))
	}
	if c.Username != "" {
		opts = append(opts, gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover), gomail.WithUsername(c.Username), gomail.WithPassword(s.Password))
	}
	return gomail.NewClient(c.Host, opts...)
}

func (p *Provider) HealthCheck(ctx context.Context, conn *core.Connection) error {
	c, s, err := parse(conn.Config, conn.Secret)
	if err != nil {
		return providers.Wrap(providers.ErrPermanent, err)
	}
	cl, err := client(c, s)
	if err != nil {
		return providers.Wrap(providers.ErrPermanent, err)
	}
	if err := cl.DialWithContext(ctx); err != nil {
		return classify(err)
	}
	_ = cl.Close()
	return nil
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

	msg := gomail.NewMsg()
	if c.FromName != "" {
		err = msg.FromFormat(c.FromName, c.FromAddress)
	} else {
		err = msg.From(c.FromAddress)
	}
	if err != nil {
		return providers.SendResult{}, providers.Errorf(providers.ErrPermanent, "from address: %v", err)
	}
	if err := msg.To(t.To...); err != nil {
		return providers.SendResult{}, providers.Errorf(providers.ErrPermanent, "recipients: %v", err)
	}
	if len(t.Cc) > 0 {
		_ = msg.Cc(t.Cc...)
	}
	if len(t.Bcc) > 0 {
		_ = msg.Bcc(t.Bcc...)
	}
	msg.Subject(render.EmailSubject(m))
	msg.SetMessageID()
	msg.SetDate()
	msg.SetGenHeader("X-Raven-Alert", m.AlertID.String())
	if m.Level == core.Critical {
		msg.SetImportance(gomail.ImportanceHigh)
	}

	var notes []string
	var total int64
	for _, a := range m.Attachments {
		if a.Path == "" {
			notes = append(notes, fmt.Sprintf("📎 %s was removed by retention", a.Filename))
			continue
		}
		if total+a.Size > maxTotal {
			notes = append(notes, fmt.Sprintf("📎 %s (%.1f MB) omitted: too large for email", a.Filename, float64(a.Size)/(1<<20)))
			continue
		}
		total += a.Size
		msg.AttachFile(a.Path, gomail.WithFileName(a.Filename), gomail.WithFileContentType(gomail.ContentType(a.ContentType)))
	}
	msg.SetBodyString(gomail.TypeTextPlain, render.EmailText(m, notes...))
	msg.AddAlternativeString(gomail.TypeTextHTML, render.EmailHTML(m, notes...))

	cl, err := client(c, s)
	if err != nil {
		return providers.SendResult{}, providers.Wrap(providers.ErrPermanent, err)
	}
	if err := cl.DialAndSendWithContext(ctx, msg); err != nil {
		return providers.SendResult{}, classify(err)
	}
	return providers.SendResult{ProviderMessageID: msg.GetMessageID(), Note: strings.Join(notes, "; ")}, nil
}

func classify(err error) error {
	var se *gomail.SendError
	if errors.As(err, &se) {
		code := se.ErrorCode()
		switch {
		case code == 535 || code == 534 || code == 530:
			return providers.Wrap(providers.ErrAuth, fmt.Errorf("SMTP authentication failed: %w", err))
		case code >= 500:
			return providers.Wrap(providers.ErrPermanent, err)
		case se.IsTemp() || (code >= 400 && code < 500):
			return providers.Wrap(providers.ErrTransient, err)
		}
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "auth") && (strings.Contains(msg, "535") || strings.Contains(msg, "534") || strings.Contains(msg, "credentials") ||
		strings.Contains(msg, "username and password") || strings.Contains(msg, "failed") || strings.Contains(msg, "invalid")) {
		return providers.Wrap(providers.ErrAuth, fmt.Errorf("SMTP authentication failed: %w", err))
	}
	var ne net.Error
	if errors.As(err, &ne) || strings.Contains(msg, "dial") || strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host") {
		return providers.Wrap(providers.ErrConnectionDown, fmt.Errorf("can't reach SMTP server: %w", err))
	}
	return providers.Wrap(providers.ErrTransient, err)
}
