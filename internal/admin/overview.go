package admin

import (
	"context"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

type SeriesPoint struct {
	At       time.Time `json:"at"`
	Info     int64     `json:"info"`
	Warning  int64     `json:"warning"`
	Critical int64     `json:"critical"`
}

type Overview struct {
	Alerts24h      int64            `json:"alerts24h"`
	AlertsPrev24h  int64            `json:"alertsPrev24h"`
	Sent24h        int64            `json:"sent24h"`
	Failed24h      int64            `json:"failed24h"`
	Held           int64            `json:"held"`
	Pending        int64            `json:"pending"`
	Projects       int64            `json:"projects"`
	ConnStatus     map[string]int64 `json:"connectionStatus"`
	Hourly         []SeriesPoint    `json:"hourly" doc:"Last 24 hours, one point per hour"`
	Daily          []SeriesPoint    `json:"daily" doc:"Last 7 days, one point per day"`
	AttachmentDisk int64            `json:"attachmentDiskBytes"`
}

func (s *Server) series(ctx context.Context, unit string, n int) ([]SeriesPoint, error) {
	rows, err := s.Pool.Query(ctx, `
		WITH buckets AS (
		  SELECT generate_series(date_trunc($1, now()) - ($2::int - 1) * ('1 '||$1)::interval, date_trunc($1, now()), ('1 '||$1)::interval) AS at
		)
		SELECT b.at,
		  count(a.id) FILTER (WHERE a.level = 'info'),
		  count(a.id) FILTER (WHERE a.level = 'warning'),
		  count(a.id) FILTER (WHERE a.level = 'critical')
		FROM buckets b
		LEFT JOIN alerts a ON date_trunc($1, a.created_at) = b.at AND NOT a.is_test
		GROUP BY b.at ORDER BY b.at`, unit, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SeriesPoint{}
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.At, &p.Info, &p.Warning, &p.Critical); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Server) registerOverview(api huma.API) {
	huma.Register(api, secured(huma.Operation{OperationID: "overview", Method: "GET", Path: "/overview", Tags: []string{"system"}}),
		func(ctx context.Context, _ *Empty) (*struct{ Body Overview }, error) {
			o := Overview{ConnStatus: map[string]int64{}}
			err := s.Pool.QueryRow(ctx, `
				SELECT
				  (SELECT count(*) FROM alerts WHERE created_at > now() - interval '24 hours' AND NOT is_test),
				  (SELECT count(*) FROM alerts WHERE created_at BETWEEN now() - interval '48 hours' AND now() - interval '24 hours' AND NOT is_test),
				  (SELECT count(*) FROM deliveries WHERE status = 'sent' AND updated_at > now() - interval '24 hours'),
				  (SELECT count(*) FROM deliveries WHERE status IN ('failed','expired') AND updated_at > now() - interval '24 hours'),
				  (SELECT count(*) FROM deliveries WHERE status = 'held'),
				  (SELECT count(*) FROM deliveries WHERE status IN ('pending','sending')),
				  (SELECT count(*) FROM projects WHERE NOT is_system)`).
				Scan(&o.Alerts24h, &o.AlertsPrev24h, &o.Sent24h, &o.Failed24h, &o.Held, &o.Pending, &o.Projects)
			if err != nil {
				return nil, err
			}
			rows, err := s.Pool.Query(ctx, `SELECT status::text, count(*) FROM connections GROUP BY status`)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var st string
				var n int64
				if err := rows.Scan(&st, &n); err == nil {
					o.ConnStatus[st] = n
				}
			}
			rows.Close()
			if o.Hourly, err = s.series(ctx, "hour", 24); err != nil {
				return nil, err
			}
			if o.Daily, err = s.series(ctx, "day", 7); err != nil {
				return nil, err
			}
			if s.Svc != nil && s.Svc.Store != nil {
				_ = filepath.WalkDir(s.Svc.Store.Dir, func(_ string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() {
						if info, err := d.Info(); err == nil {
							o.AttachmentDisk += info.Size()
						}
					}
					return nil
				})
			}
			return &struct{ Body Overview }{o}, nil
		})
}
