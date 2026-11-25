// Package whatsapp is a thin provider adapter over the WhatsApp manager.
package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"golang.org/x/image/draw"
	"google.golang.org/protobuf/proto"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/core/render"
	"github.com/FunkyScientist/raven/internal/providers"
	wa "github.com/FunkyScientist/raven/internal/whatsapp"
)

const (
	maxImage    = 16 << 20
	maxDocument = 100 << 20
)

type Target struct {
	JID     string `json:"jid"`
	Display string `json:"display,omitempty"`
}

type Provider struct {
	M *wa.Manager
}

func New(m *wa.Manager) *Provider { return &Provider{M: m} }

func (*Provider) Kind() core.Kind { return core.WhatsApp }

func (*Provider) ValidateConfig(_, _ json.RawMessage) error { return nil }

func validPhone(s string) bool {
	if len(s) < 8 || len(s) > 15 || s[0] == '0' {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func parseTarget(raw json.RawMessage) (types.JID, Target, error) {
	var t Target
	if err := json.Unmarshal(raw, &t); err != nil {
		return types.JID{}, t, errors.New("invalid WhatsApp target")
	}
	jid, err := types.ParseJID(strings.TrimSpace(t.JID))
	if err != nil || jid.User == "" {
		return jid, t, errors.New("pick a chat or enter a phone number")
	}
	switch jid.Server {
	case types.DefaultUserServer:
		if !validPhone(jid.User) {
			return jid, t, errors.New("enter the number in international format: country code then number, 8 to 15 digits")
		}
	case types.GroupServer, types.HiddenUserServer:
	default:
		return jid, t, fmt.Errorf("unsupported chat type %q", jid.Server)
	}
	return jid, t, nil
}

func (*Provider) ValidateTarget(raw json.RawMessage) error {
	_, _, err := parseTarget(raw)
	return err
}

func (p *Provider) client(c *core.Connection) (*whatsmeow.Client, error) {
	cli := p.M.Client(c.ID)
	if cli == nil || !cli.IsConnected() {
		return nil, providers.Errorf(providers.ErrConnectionDown, "WhatsApp isn't connected")
	}
	if !cli.IsLoggedIn() {
		return nil, providers.Errorf(providers.ErrAuth, "WhatsApp is logged out; re-link required")
	}
	return cli, nil
}

func (p *Provider) HealthCheck(_ context.Context, c *core.Connection) error {
	_, err := p.client(c)
	return err
}

func (p *Provider) ListTargets(ctx context.Context, c *core.Connection, refresh bool) ([]providers.Target, error) {
	return p.M.Chats(ctx, c.ID, refresh)
}

func (p *Provider) Send(ctx context.Context, c *core.Connection, d *core.Destination, m *core.Message) (providers.SendResult, error) {
	cli, err := p.client(c)
	if err != nil {
		return providers.SendResult{}, err
	}
	jid, _, err := parseTarget(d.Target)
	if err != nil {
		return providers.SendResult{}, providers.Wrap(providers.ErrPermanent, err)
	}

	var files []core.Attachment
	var notes []string
	for _, a := range m.Attachments {
		switch {
		case a.Path == "":
			notes = append(notes, "📎 "+a.Filename+" was removed by retention")
		case a.Size > maxDocument:
			notes = append(notes, fmt.Sprintf("📎 %s (%.1f MB) omitted: too large for WhatsApp", a.Filename, float64(a.Size)/(1<<20)))
		default:
			files = append(files, a)
		}
	}
	text := render.WhatsAppText(m, notes...)

	if len(files) == 0 {
		resp, err := cli.SendMessage(ctx, jid, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(text)}})
		if err != nil {
			return providers.SendResult{}, classify(err)
		}
		return providers.SendResult{ProviderMessageID: resp.ID}, nil
	}

	var firstID string
	for i, f := range files {
		caption := ""
		if i == 0 {
			caption = text
		}
		msg, err := p.media(ctx, cli, f, caption)
		if err != nil {
			if i == 0 {
				return providers.SendResult{}, err
			}
			notes = append(notes, "📎 "+f.Filename+" failed to upload")
			continue
		}
		resp, err := cli.SendMessage(ctx, jid, msg)
		if err != nil {
			if i == 0 {
				return providers.SendResult{}, classify(err)
			}
			continue
		}
		if i == 0 {
			firstID = resp.ID
		}
	}
	return providers.SendResult{ProviderMessageID: firstID, Note: strings.Join(notes, "; ")}, nil
}

func isImage(ct string) bool {
	return ct == "image/jpeg" || ct == "image/png"
}

func (p *Provider) media(ctx context.Context, cli *whatsmeow.Client, f core.Attachment, caption string) (*waE2E.Message, error) {
	data, err := f.Read()
	if err != nil {
		return nil, providers.Errorf(providers.ErrPermanent, "read attachment %s: %v", f.Filename, err)
	}
	if isImage(f.ContentType) && len(data) <= maxImage {
		up, err := cli.Upload(ctx, data, whatsmeow.MediaImage)
		if err != nil {
			return nil, classify(err)
		}
		im := &waE2E.ImageMessage{
			Caption: proto.String(caption), Mimetype: proto.String(f.ContentType),
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(uint64(len(data))),
		}
		if thumb, w, h := thumbnail(data); thumb != nil {
			im.JPEGThumbnail = thumb
			im.Width, im.Height = proto.Uint32(uint32(w)), proto.Uint32(uint32(h))
		}
		return &waE2E.Message{ImageMessage: im}, nil
	}
	up, err := cli.Upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return nil, classify(err)
	}
	ct := f.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		Caption: proto.String(caption), Mimetype: proto.String(ct), FileName: proto.String(f.Filename), Title: proto.String(f.Filename),
		URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(uint64(len(data))),
	}}, nil
}

// thumbnail returns a small JPEG preview and the original dimensions.
func thumbnail(data []byte) ([]byte, int, int) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return nil, 0, 0
	}
	const max = 72
	tw, th := max, h*max/w
	if h > w {
		th, tw = max, w*max/h
	}
	dst := image.NewRGBA(image.Rect(0, 0, max1(tw), max1(th)))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 60}); err != nil {
		return nil, w, h
	}
	return buf.Bytes(), w, h
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

func classify(err error) error {
	switch {
	case errors.Is(err, whatsmeow.ErrNotConnected), errors.Is(err, whatsmeow.ErrIQTimedOut), errors.Is(err, context.DeadlineExceeded):
		return providers.Wrap(providers.ErrConnectionDown, err)
	case errors.Is(err, whatsmeow.ErrNotLoggedIn):
		return providers.Wrap(providers.ErrAuth, err)
	}
	msg := err.Error()
	if strings.Contains(msg, "not on WhatsApp") || strings.Contains(msg, "not a participant") || strings.Contains(msg, "item-not-found") ||
		strings.Contains(msg, "forbidden") || strings.Contains(msg, "406") {
		return providers.Wrap(providers.ErrPermanent, err)
	}
	return providers.Wrap(providers.ErrTransient, err)
}
