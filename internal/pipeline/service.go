// Package pipeline ingests alerts and delivers them through providers.
package pipeline

import (
	"context"
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"golang.org/x/time/rate"

	"github.com/FunkyScientist/raven/internal/attachments"
	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/crypto"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/events"
	"github.com/FunkyScientist/raven/internal/health"
	"github.com/FunkyScientist/raven/internal/jobs"
	"github.com/FunkyScientist/raven/internal/providers"
)

type Limits struct {
	MaxAttachmentBytes int64
	MaxAlertBytes      int64
	MaxFiles           int
}

type Service struct {
	Pool      *pgxpool.Pool
	Q         *gen.Queries
	Keys      *crypto.Keyring
	Providers providers.Registry
	Bus       *events.Bus
	Log       *slog.Logger
	Store     *attachments.Store
	River     *river.Client[pgx.Tx]
	Limits    Limits

	mu           sync.Mutex
	connLimiters map[uuid.UUID]*rate.Limiter
	projLimiters map[uuid.UUID]*projLimiter
}

type projLimiter struct {
	perMin int32
	lim    *rate.Limiter
}

func New(pool *pgxpool.Pool, keys *crypto.Keyring, reg providers.Registry, bus *events.Bus, store *attachments.Store, log *slog.Logger, lim Limits) *Service {
	return &Service{
		Pool: pool, Q: gen.New(pool), Keys: keys, Providers: reg, Bus: bus, Store: store, Log: log, Limits: lim,
		connLimiters: map[uuid.UUID]*rate.Limiter{},
		projLimiters: map[uuid.UUID]*projLimiter{},
	}
}

// --- connections -------------------------------------------------------------

// Connection loads a connection and decrypts its secret.
func (s *Service) Connection(ctx context.Context, row gen.Connection) (*core.Connection, error) {
	c := &core.Connection{ID: row.ID, Kind: core.Kind(row.Kind), Name: row.Name, Config: row.Config, Secret: json.RawMessage(`{}`)}
	if len(row.SecretEnc) > 0 {
		plain, err := s.Keys.Decrypt(row.SecretEnc, row.ID[:])
		if err != nil {
			return nil, providers.Wrap(providers.ErrAuth, err)
		}
		c.Secret = plain
	}
	return c, nil
}

// EncryptSecret seals a secret for a connection.
func (s *Service) EncryptSecret(connID uuid.UUID, secret json.RawMessage) ([]byte, error) {
	return s.Keys.Encrypt(secret, connID[:])
}

type StatusEvent struct {
	ID     uuid.UUID `json:"id"`
	Status string    `json:"status"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// SetStatus records a connection status change and reacts to transitions.
func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, st health.Status, reason string, failures int) (gen.Connection, error) {
	prev, err := s.Q.GetConnection(ctx, id)
	if err != nil {
		return prev, err
	}
	if !prev.Enabled && st != health.Disabled {
		st = health.Disabled
		reason = "turned off"
	}
	row, err := s.Q.SetConnectionStatus(ctx, gen.SetConnectionStatusParams{
		ID: id, Status: gen.ConnectionStatus(st), StatusReason: reason, ConsecutiveFailures: int32(failures),
	})
	if err != nil {
		return row, err
	}
	if prev.Status == row.Status {
		return row, nil
	}
	_ = s.Q.InsertConnectionEvent(ctx, gen.InsertConnectionEventParams{ConnectionID: id, Status: row.Status, Reason: reason})
	s.Bus.Publish("connection.status", StatusEvent{ID: id, Status: string(row.Status), Reason: reason, At: time.Now()})
	s.Log.Info("connection status", "connection_id", id, "from", prev.Status, "to", row.Status, "reason", reason)

	from, to := health.Status(prev.Status), health.Status(row.Status)
	if to == health.Healthy || to == health.Degraded {
		if from.IsDown() || from == health.Unknown {
			if _, err := s.River.Insert(ctx, jobs.ReleaseHeld{ConnectionID: id}, nil); err != nil {
				s.Log.Warn("enqueue release_held", "err", err)
			}
		}
	}
	s.notifyStatus(ctx, prev, row)
	return row, nil
}

// --- rate limits -------------------------------------------------------------

func (s *Service) connLimiter(id uuid.UUID, kind core.Kind) *rate.Limiter {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.connLimiters[id]; ok {
		return l
	}
	var l *rate.Limiter
	switch kind {
	case core.WhatsApp:
		l = rate.NewLimiter(rate.Every(3*time.Second), 3)
	case core.Discord:
		l = rate.NewLimiter(rate.Every(400*time.Millisecond), 5)
	case core.Graph:
		l = rate.NewLimiter(4, 4)
	case core.SMTP:
		l = rate.NewLimiter(2, 2)
	default:
		l = rate.NewLimiter(1, 1)
	}
	s.connLimiters[id] = l
	return l
}

// waitConn paces sends per connection; WhatsApp gets ±1s jitter.
func (s *Service) waitConn(ctx context.Context, id uuid.UUID, kind core.Kind) error {
	if err := s.connLimiter(id, kind).Wait(ctx); err != nil {
		return err
	}
	if kind == core.WhatsApp {
		j := time.Duration(rand.Int64N(int64(time.Second)))
		select {
		case <-time.After(j):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// allowProject is a per-project token bucket (alerts per minute).
func (s *Service) allowProject(p gen.Project) (bool, time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pl, ok := s.projLimiters[p.ID]
	if !ok || pl.perMin != p.RateLimitPerMinute {
		per := max(p.RateLimitPerMinute, 1)
		pl = &projLimiter{perMin: per, lim: rate.NewLimiter(rate.Limit(float64(per)/60), int(per))}
		s.projLimiters[p.ID] = pl
	}
	r := pl.lim.Reserve()
	if d := r.Delay(); d > 0 {
		r.Cancel()
		return false, d
	}
	return true, 0
}
