package whatsapp

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/health"
)

const linkTimeout = 3 * time.Minute

var phoneRE = regexp.MustCompile(`^\d{7,15}$`)

// Link starts a QR or pairing-code flow. Progress is published over the bus:
// wa.qr, wa.pair_code, wa.linked, wa.link_failed.
func (m *Manager) Link(ctx context.Context, id uuid.UUID, method, phone string) error {
	phone = strings.TrimLeft(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone), "0")
	if method == "pair_code" && !phoneRE.MatchString(phone) {
		return errors.New("enter the full number with country code, digits only (e.g. 923001234567)")
	}
	if method != "qr" && method != "pair_code" {
		return errors.New("method must be qr or pair_code")
	}

	// tear down any existing session; destinations point at the connection, so they keep working
	if old := m.takeClient(id); old != nil {
		if old.IsLoggedIn() {
			lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			_ = old.Logout(lctx)
			cancel()
		}
		old.Disconnect()
	}

	dev := m.container.NewDevice()
	cli := m.newClient(id, dev)
	lctx, cancel := context.WithTimeout(m.ctx, linkTimeout)
	m.mu.Lock()
	m.clients[id] = &entry{client: cli, linking: true, cancelLink: cancel}
	m.mu.Unlock()

	qr, err := cli.GetQRChannel(lctx)
	if err != nil {
		cancel()
		m.takeClient(id)
		return err
	}
	if err := cli.Connect(); err != nil {
		cancel()
		m.takeClient(id)
		return errors.New("can't reach WhatsApp: " + err.Error())
	}
	m.setStatus(id, health.PendingLink, "waiting for the phone to link")

	go func() {
		defer cancel()
		paired := false
		for item := range qr {
			switch {
			case item.Event == whatsmeow.QRChannelEventCode:
				if method == "qr" {
					m.bus.Publish("wa.qr", map[string]any{"connectionId": id, "code": item.Code, "expiresIn": int(item.Timeout.Seconds())})
				} else if !paired {
					paired = true
					code, err := cli.PairPhone(lctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Raven)")
					if err != nil {
						m.failLink(id, cli, "couldn't request a pairing code: "+err.Error())
						return
					}
					m.bus.Publish("wa.pair_code", map[string]any{"connectionId": id, "code": code})
				}
			case item == whatsmeow.QRChannelSuccess:
				return // onPaired handles it
			case item.Event == "error":
				msg := "linking failed"
				if item.Error != nil {
					msg += ": " + item.Error.Error()
				}
				m.failLink(id, cli, msg)
				return
			case item == whatsmeow.QRChannelTimeout:
				m.failLink(id, cli, "timed out waiting for the phone")
				return
			default:
				if item.Event != "" && item.Event != "success" {
					m.failLink(id, cli, "linking stopped: "+item.Event)
					return
				}
			}
		}
		// channel closed without success: context timeout or cancellation
		m.mu.Lock()
		e := m.clients[id]
		still := e != nil && e.client == cli && e.linking
		m.mu.Unlock()
		if still {
			m.failLink(id, cli, "timed out waiting for the phone")
		}
	}()
	return nil
}

func (m *Manager) failLink(id uuid.UUID, cli *whatsmeow.Client, reason string) {
	m.mu.Lock()
	if e, ok := m.clients[id]; ok && e.client == cli {
		delete(m.clients, id)
	}
	m.mu.Unlock()
	cli.Disconnect()
	m.bus.Publish("wa.link_failed", map[string]any{"connectionId": id, "reason": reason})
	m.setStatus(id, health.PendingLink, reason)
}

func (m *Manager) onPaired(id uuid.UUID, cli *whatsmeow.Client, ev *events.PairSuccess) {
	ctx, cancel := context.WithTimeout(m.ctx, 15*time.Second)
	defer cancel()
	jid := ev.ID.String()
	if err := m.svc.Q.SetConnectionJID(ctx, gen.SetConnectionJIDParams{ID: id, WaJid: &jid}); err != nil {
		m.log.Error("save jid", "err", err)
	}
	m.mu.Lock()
	if e, ok := m.clients[id]; ok && e.client == cli {
		e.linking = false
		e.cancelLink = nil
	}
	delete(m.chats, id)
	m.mu.Unlock()
	m.bus.Publish("wa.linked", map[string]any{"connectionId": id, "jid": jid, "pushName": ev.BusinessName})
	m.setStatus(id, health.Healthy, "")
	m.log.Info("whatsapp linked", "connection_id", id, "jid", jid)
}
