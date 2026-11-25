package whatsapp

import (
	"github.com/google/uuid"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/FunkyScientist/raven/internal/health"
)

// handle translates whatsmeow events into connection statuses.
func (m *Manager) handle(id uuid.UUID, cli *whatsmeow.Client, evt any) {
	m.mu.Lock()
	e := m.clients[id]
	linking := e != nil && e.linking && e.client == cli
	m.mu.Unlock()

	switch ev := evt.(type) {
	case *events.PairSuccess:
		m.onPaired(id, cli, ev)
	case *events.Connected:
		if linking {
			return // finishLink reports success
		}
		m.setStatus(id, health.Healthy, "")
	case *events.Disconnected:
		if !linking {
			m.setStatus(id, health.Disconnected, "connection to WhatsApp dropped; reconnecting")
		}
	case *events.KeepAliveTimeout:
		m.setStatus(id, health.Degraded, "WhatsApp isn't answering keep-alives")
	case *events.KeepAliveRestored:
		m.setStatus(id, health.Healthy, "")
	case *events.LoggedOut:
		m.dropClient(id, cli)
		m.setStatus(id, health.NeedsAction, "logged out from the phone; re-link required")
	case *events.StreamReplaced:
		m.dropClient(id, cli)
		m.setStatus(id, health.NeedsAction, "session was opened somewhere else; re-link required")
	case *events.TemporaryBan:
		m.setStatus(id, health.NeedsAction, ev.String())
	case *events.ClientOutdated:
		m.setStatus(id, health.NeedsAction, "WhatsApp says this client is outdated; update Raven")
	case *events.ConnectFailure:
		if ev.Reason.IsLoggedOut() {
			m.dropClient(id, cli)
			m.setStatus(id, health.NeedsAction, "logged out ("+ev.Reason.String()+"); re-link required")
		} else {
			m.setStatus(id, health.Disconnected, "connect failed: "+ev.Reason.String())
		}
	}
}

// dropClient forgets a client whose session is gone (the store was cleared by whatsmeow).
func (m *Manager) dropClient(id uuid.UUID, cli *whatsmeow.Client) {
	m.mu.Lock()
	if e, ok := m.clients[id]; ok && e.client == cli && !e.linking {
		delete(m.clients, id)
	}
	delete(m.chats, id)
	m.mu.Unlock()
	go cli.Disconnect()
}
