package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/FunkyScientist/raven/internal/providers"
)

type chatCache struct {
	at      time.Time
	targets []providers.Target
}

// Chats lists groups and contacts, cached for 5 minutes.
func (m *Manager) Chats(ctx context.Context, id uuid.UUID, refresh bool) ([]providers.Target, error) {
	m.mu.Lock()
	if c, ok := m.chats[id]; ok && !refresh && time.Since(c.at) < 5*time.Minute {
		m.mu.Unlock()
		return c.targets, nil
	}
	m.mu.Unlock()

	cli := m.Client(id)
	if cli == nil || !cli.IsLoggedIn() {
		return nil, errors.New("WhatsApp isn't connected")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	groups, err := cli.GetJoinedGroups(gctx)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	out := make([]providers.Target, 0, len(groups))
	for _, g := range groups {
		out = append(out, providers.Target{
			ID: g.JID.String(), Name: g.Name, Kind: "group",
			Subtitle: fmt.Sprintf("%d members", len(g.Participants)),
		})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })

	contacts, err := cli.Store.Contacts.GetAllContacts(gctx)
	if err == nil {
		var cs []providers.Target
		for jid, c := range contacts {
			if jid.Server != "s.whatsapp.net" {
				continue
			}
			name := c.FullName
			if name == "" {
				name = c.FirstName
			}
			if name == "" {
				name = c.PushName
			}
			if name == "" {
				name = c.BusinessName
			}
			if name == "" {
				continue
			}
			cs = append(cs, providers.Target{ID: jid.String(), Name: name, Kind: "contact", Subtitle: "+" + jid.User})
		}
		sort.Slice(cs, func(i, j int) bool { return strings.ToLower(cs[i].Name) < strings.ToLower(cs[j].Name) })
		out = append(out, cs...)
	}

	m.mu.Lock()
	m.chats[id] = chatCache{at: time.Now(), targets: out}
	m.mu.Unlock()
	return out, nil
}
