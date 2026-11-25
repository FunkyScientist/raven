package admin

import (
	"context"
	"encoding/json"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/FunkyScientist/raven/internal/db/gen"
)

type AuditEntry struct {
	ID         int64           `json:"id"`
	Action     string          `json:"action"`
	AdminEmail string          `json:"adminEmail"`
	TargetType string          `json:"targetType"`
	TargetID   string          `json:"targetId"`
	Metadata   json.RawMessage `json:"metadata"`
	IP         string          `json:"ip"`
	At         time.Time       `json:"at"`
}

func (s *Server) registerAudit(api huma.API) {
	type in struct {
		Before int64  `query:"before" doc:"Cursor: return entries with id lower than this"`
		Action string `query:"action" doc:"Filter by action prefix"`
		Limit  int32  `query:"limit" default:"50" minimum:"1" maximum:"200"`
	}
	type out struct {
		Body struct {
			Items      []AuditEntry `json:"items"`
			NextCursor int64        `json:"nextCursor,omitempty"`
		}
	}
	huma.Register(api, secured(huma.Operation{OperationID: "list-audit", Method: "GET", Path: "/audit", Tags: []string{"system"}}),
		func(ctx context.Context, i *in) (*out, error) {
			arg := gen.ListAuditParams{Limit: i.Limit}
			if i.Before > 0 {
				arg.Before = &i.Before
			}
			if i.Action != "" {
				arg.Action = &i.Action
			}
			rows, err := s.q.ListAudit(ctx, arg)
			if err != nil {
				return nil, err
			}
			o := &out{}
			o.Body.Items = make([]AuditEntry, 0, len(rows))
			for _, r := range rows {
				ip := ""
				if r.Ip != nil {
					ip = r.Ip.String()
				}
				o.Body.Items = append(o.Body.Items, AuditEntry{ID: r.ID, Action: r.Action, AdminEmail: r.AdminEmail, TargetType: r.TargetType, TargetID: r.TargetID, Metadata: r.Metadata, IP: ip, At: r.At})
			}
			if len(rows) == int(i.Limit) {
				o.Body.NextCursor = rows[len(rows)-1].ID
			}
			return o, nil
		})
}
