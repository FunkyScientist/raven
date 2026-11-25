package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/core/render"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/health"
	"github.com/FunkyScientist/raven/internal/jobs"
)

type digest struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Level   string `json:"level"`
}

type ReleaseWorker struct {
	river.WorkerDefaults[jobs.ReleaseHeld]
	S *Service
}

func (w *ReleaseWorker) Work(ctx context.Context, job *river.Job[jobs.ReleaseHeld]) error {
	_, err := w.S.ReleaseHeld(ctx, job.Args.ConnectionID, false)
	return err
}

type ReleaseResult struct {
	Released   int `json:"released"`
	Digested   int `json:"digested"`
	Expired    int `json:"expired"`
	DigestSent int `json:"digests"`
}

// ReleaseHeld moves held deliveries back to pending (or into a digest).
// force skips the connection status check (manual release from the dashboard).
func (s *Service) ReleaseHeld(ctx context.Context, connID uuid.UUID, force bool) (ReleaseResult, error) {
	var res ReleaseResult
	conn, err := s.Q.GetConnection(ctx, connID)
	if err != nil {
		return res, err
	}
	if !force && health.Status(conn.Status).IsDown() {
		return res, nil
	}
	var published []gen.Delivery
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.Q.WithTx(tx)
		held, err := q.ListHeldForConnection(ctx, connID)
		if err != nil {
			return err
		}
		if len(held) == 0 {
			return nil
		}
		projects := map[uuid.UUID]gen.Project{}
		groups := map[uuid.UUID][]gen.ListHeldForConnectionRow{}
		var order []uuid.UUID
		now := time.Now()
		for _, h := range held {
			if h.AlertExpiresAt != nil && h.AlertExpiresAt.Before(now) {
				row, err := q.SetDeliveryStatus(ctx, gen.SetDeliveryStatusParams{ID: h.ID, Status: gen.DeliveryStatusExpired, LastError: "expired while held"})
				if err != nil {
					return err
				}
				published = append(published, row)
				res.Expired++
				continue
			}
			key := uuid.Nil
			if h.DestinationID != nil {
				key = *h.DestinationID
			}
			if _, ok := groups[key]; !ok {
				order = append(order, key)
			}
			groups[key] = append(groups[key], h)
			if _, ok := projects[h.ProjectID]; !ok {
				p, err := q.GetProject(ctx, h.ProjectID)
				if err != nil {
					return err
				}
				projects[h.ProjectID] = p
			}
		}

		var inserts []river.InsertManyParams
		for _, key := range order {
			g := groups[key]
			p := projects[g[0].ProjectID]
			if key != uuid.Nil && p.DigestOnReconnect && len(g) >= int(p.DigestThreshold) && g[0].DigestBody == nil {
				dg := buildDigest(conn.Name, g)
				b, _ := json.Marshal(dg)
				body := string(b)
				latest := g[len(g)-1]
				dd, err := q.InsertDelivery(ctx, gen.InsertDeliveryParams{
					ID: uuid.Must(uuid.NewV7()), AlertID: latest.AlertID, DestinationID: latest.DestinationID,
					ConnectionID: connID, Status: gen.DeliveryStatusPending, DigestBody: &body,
				})
				if err != nil {
					return err
				}
				ids := make([]uuid.UUID, len(g))
				for i, h := range g {
					ids[i] = h.ID
				}
				if err := q.SuppressIntoDigest(ctx, gen.SuppressIntoDigestParams{DigestID: dd.ID, Ids: ids}); err != nil {
					return err
				}
				inserts = append(inserts, river.InsertManyParams{Args: jobs.Deliver{DeliveryID: dd.ID}})
				published = append(published, dd)
				for _, h := range g {
					published = append(published, gen.Delivery{ID: h.ID, AlertID: h.AlertID, ConnectionID: connID, Status: gen.DeliveryStatusSuppressed})
				}
				res.Digested += len(g)
				res.DigestSent++
				continue
			}
			for _, h := range g {
				row, err := q.SetDeliveryStatus(ctx, gen.SetDeliveryStatusParams{ID: h.ID, Status: gen.DeliveryStatusPending, LastError: ""})
				if err != nil {
					return err
				}
				inserts = append(inserts, river.InsertManyParams{Args: jobs.Deliver{DeliveryID: h.ID}})
				published = append(published, row)
				res.Released++
			}
		}
		if len(inserts) > 0 {
			if _, err := s.River.InsertManyTx(ctx, tx, inserts); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	for _, d := range published {
		s.publishDelivery(d)
	}
	if res.Released+res.Digested+res.Expired > 0 {
		s.Log.Info("released held deliveries", "connection_id", connID, "released", res.Released, "digested", res.Digested, "expired", res.Expired)
	}
	return res, nil
}

func buildDigest(connName string, g []gen.ListHeldForConnectionRow) digest {
	first, last := g[0].AlertCreatedAt, g[len(g)-1].AlertCreatedAt
	worst := core.Info
	items := make([]gen.ListHeldForConnectionRow, len(g))
	copy(items, g)
	for _, h := range g {
		if core.Level(h.AlertLevel).Rank() > worst.Rank() {
			worst = core.Level(h.AlertLevel)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		ri, rj := core.Level(items[i].AlertLevel).Rank(), core.Level(items[j].AlertLevel).Rank()
		if ri != rj {
			return ri > rj
		}
		return items[i].AlertCreatedAt.After(items[j].AlertCreatedAt)
	})
	var b strings.Builder
	for i, h := range items {
		if i == 15 {
			fmt.Fprintf(&b, "…and %d more", len(items)-15)
			break
		}
		title := h.AlertSubject
		if title == "" {
			title = render.Truncate(strings.SplitN(h.AlertMessage, "\n", 2)[0], 80)
		}
		fmt.Fprintf(&b, "%s **%s** · %s\n", render.Emoji(core.Level(h.AlertLevel)), title, h.AlertCreatedAt.UTC().Format("15:04"))
	}
	return digest{
		Subject: fmt.Sprintf("📬 %d alerts were held while %s was disconnected (%s–%s UTC)",
			len(g), connName, first.UTC().Format("15:04"), last.UTC().Format("15:04")),
		Body:  strings.TrimSpace(b.String()),
		Level: string(worst),
	}
}
