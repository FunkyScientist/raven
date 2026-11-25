// Package whatsapp owns the whatsmeow clients (one per WhatsApp connection).
package whatsapp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCompanionReg"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/events"
	"github.com/FunkyScientist/raven/internal/health"
	"github.com/FunkyScientist/raven/internal/pipeline"
)

const Schema = "whatsmeow"

type entry struct {
	client     *whatsmeow.Client
	linking    bool
	cancelLink context.CancelFunc
}

type Manager struct {
	svc       *pipeline.Service
	bus       *events.Bus
	log       *slog.Logger
	db        *sql.DB
	container *sqlstore.Container

	mu      sync.Mutex
	clients map[uuid.UUID]*entry
	chats   map[uuid.UUID]chatCache

	ctx    context.Context
	cancel context.CancelFunc
}

func init() {
	store.SetOSInfo("Raven", [3]uint32{1, 0, 0})
	store.DeviceProps.PlatformType = waCompanionReg.DeviceProps_DESKTOP.Enum()
	store.DeviceProps.RequireFullSync = proto.Bool(false)
}

// New opens the whatsmeow store in its own schema on the same database.
func New(ctx context.Context, dbURL string, svc *pipeline.Service, bus *events.Bus, log *slog.Logger) (*Manager, error) {
	cfg, err := pgx.ParseConfig(dbURL)
	if err != nil {
		return nil, err
	}
	cfg.RuntimeParams["search_path"] = Schema
	cfg.RuntimeParams["application_name"] = "raven-whatsapp"
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	if _, err := db.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS `+Schema); err != nil {
		return nil, fmt.Errorf("create whatsmeow schema: %w", err)
	}
	wl := newLogger(log.With("component", "whatsmeow"))
	container := sqlstore.NewWithDB(db, "postgres", wl.Sub("store"))
	if err := container.Upgrade(ctx); err != nil {
		return nil, fmt.Errorf("whatsmeow store upgrade: %w", err)
	}
	mctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		svc: svc, bus: bus, log: log.With("component", "whatsapp"), db: db, container: container,
		clients: map[uuid.UUID]*entry{}, chats: map[uuid.UUID]chatCache{}, ctx: mctx, cancel: cancel,
	}, nil
}

// Start connects every linked WhatsApp connection and begins health polling.
func (m *Manager) StartAll(ctx context.Context) error {
	conns, err := m.svc.Q.ListConnectionsByKind(ctx, gen.ConnectionKindWhatsapp)
	if err != nil {
		return err
	}
	for _, c := range conns {
		if c.Enabled {
			m.Start(ctx, c.ID)
		}
	}
	go m.poll()
	return nil
}

// Start (re)connects a linked connection. Unlinked connections are marked pending_link.
func (m *Manager) Start(ctx context.Context, id uuid.UUID) {
	c, err := m.svc.Q.GetConnection(ctx, id)
	if err != nil {
		return
	}
	if c.WaJid == nil || *c.WaJid == "" {
		if c.Status != gen.ConnectionStatusPendingLink {
			m.setStatus(id, health.PendingLink, "link a phone to start sending")
		}
		return
	}
	jid, err := types.ParseJID(*c.WaJid)
	if err != nil {
		m.setStatus(id, health.NeedsAction, "stored device ID is invalid; re-link required")
		return
	}
	dev, err := m.container.GetDevice(ctx, jid)
	if err != nil || dev == nil {
		m.setStatus(id, health.NeedsAction, "WhatsApp session not found; re-link required")
		return
	}
	m.mu.Lock()
	if e, ok := m.clients[id]; ok && e.client != nil {
		m.mu.Unlock()
		if !e.client.IsConnected() {
			go m.connect(id, e.client)
		}
		return
	}
	cli := m.newClient(id, dev)
	m.clients[id] = &entry{client: cli}
	m.mu.Unlock()
	go m.connect(id, cli)
}

func (m *Manager) connect(id uuid.UUID, cli *whatsmeow.Client) {
	if err := cli.Connect(); err != nil {
		m.log.Warn("connect failed", "connection_id", id, "err", err)
		m.setStatus(id, health.Disconnected, "can't connect to WhatsApp: "+err.Error())
	}
}

func (m *Manager) newClient(id uuid.UUID, dev *store.Device) *whatsmeow.Client {
	cli := whatsmeow.NewClient(dev, newLogger(m.log.With("connection_id", id)))
	cli.EnableAutoReconnect = true
	cli.AutoTrustIdentity = true
	cli.ManualHistorySyncDownload = true
	cli.AddEventHandler(func(evt any) { m.handle(id, cli, evt) })
	return cli
}

// Client returns the live client for a connection (nil if none).
func (m *Manager) Client(id uuid.UUID) *whatsmeow.Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.clients[id]; ok && !e.linking {
		return e.client
	}
	return nil
}

// Check reports the current state and records it.
func (m *Manager) Check(ctx context.Context, id uuid.UUID) (gen.Connection, error) {
	c, err := m.svc.Q.GetConnection(ctx, id)
	if err != nil {
		return c, err
	}
	cli := m.Client(id)
	switch {
	case c.Status == gen.ConnectionStatusPendingLink:
		return c, nil
	case cli == nil:
		if c.WaJid != nil {
			m.Start(ctx, id)
		}
		return m.svc.SetStatus(ctx, id, health.Disconnected, "not connected; reconnecting", int(c.ConsecutiveFailures)+1)
	case !cli.IsLoggedIn():
		if cli.IsConnected() {
			return m.svc.SetStatus(ctx, id, health.NeedsAction, "logged out; re-link required", int(c.ConsecutiveFailures)+1)
		}
		return m.svc.SetStatus(ctx, id, health.Disconnected, "not connected; reconnecting", int(c.ConsecutiveFailures)+1)
	default:
		return m.svc.SetStatus(ctx, id, health.Healthy, "", 0)
	}
}

// poll catches silent disconnects every minute.
func (m *Manager) poll() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-t.C:
		}
		m.mu.Lock()
		ids := make([]uuid.UUID, 0, len(m.clients))
		for id, e := range m.clients {
			if !e.linking {
				ids = append(ids, id)
			}
		}
		m.mu.Unlock()
		for _, id := range ids {
			ctx, cancel := context.WithTimeout(m.ctx, 15*time.Second)
			c, err := m.svc.Q.GetConnection(ctx, id)
			if err == nil && c.Enabled && c.Status != gen.ConnectionStatusNeedsAction {
				_, _ = m.Check(ctx, id)
			}
			cancel()
		}
	}
}

// Stop disconnects a client without logging out (connection turned off).
func (m *Manager) Stop(id uuid.UUID) {
	m.mu.Lock()
	e, ok := m.clients[id]
	delete(m.clients, id)
	m.mu.Unlock()
	if ok {
		if e.cancelLink != nil {
			e.cancelLink()
		}
		if e.client != nil {
			e.client.Disconnect()
		}
	}
}

// Remove logs out and deletes the session (connection deleted).
func (m *Manager) Remove(ctx context.Context, id uuid.UUID) {
	cli := m.takeClient(id)
	if cli == nil {
		return
	}
	if cli.IsLoggedIn() {
		lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if err := cli.Logout(lctx); err != nil {
			_ = cli.Store.Delete(ctx)
		}
		cancel()
	} else if cli.Store.ID != nil {
		_ = cli.Store.Delete(ctx)
	}
	cli.Disconnect()
}

// Unlink logs out but keeps the connection (and its destinations).
func (m *Manager) Unlink(ctx context.Context, id uuid.UUID) error {
	m.Remove(ctx, id)
	if err := m.svc.Q.SetConnectionJID(ctx, gen.SetConnectionJIDParams{ID: id, WaJid: nil}); err != nil {
		return err
	}
	_, err := m.svc.SetStatus(ctx, id, health.PendingLink, "unlinked from the dashboard", 0)
	return err
}

func (m *Manager) takeClient(id uuid.UUID) *whatsmeow.Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.clients[id]
	if !ok {
		return nil
	}
	if e.cancelLink != nil {
		e.cancelLink()
	}
	delete(m.clients, id)
	delete(m.chats, id)
	return e.client
}

// Close disconnects everything (graceful shutdown).
func (m *Manager) Close() {
	m.cancel()
	m.mu.Lock()
	for _, e := range m.clients {
		if e.client != nil {
			e.client.Disconnect()
		}
	}
	m.clients = map[uuid.UUID]*entry{}
	m.mu.Unlock()
	_ = m.db.Close()
}

func (m *Manager) setStatus(id uuid.UUID, st health.Status, reason string) {
	ctx, cancel := context.WithTimeout(m.ctx, 10*time.Second)
	defer cancel()
	failures := 0
	if st != health.Healthy {
		if c, err := m.svc.Q.GetConnection(ctx, id); err == nil {
			failures = int(c.ConsecutiveFailures) + 1
		}
	}
	if _, err := m.svc.SetStatus(ctx, id, st, reason, failures); err != nil && !errors.Is(err, context.Canceled) {
		m.log.Warn("set status", "connection_id", id, "err", err)
	}
}
