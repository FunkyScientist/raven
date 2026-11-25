package admin

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/FunkyScientist/raven/internal/pipeline"
)

type ConfigOutput struct {
	Body struct {
		APIURL       string `json:"apiUrl"`
		DashboardURL string `json:"dashboardUrl"`
		Version      string `json:"version"`
	}
}

func (s *Server) registerSystem(api huma.API) {
	huma.Register(api, secured(huma.Operation{OperationID: "get-config", Method: "GET", Path: "/config", Tags: []string{"system"}}),
		func(ctx context.Context, _ *Empty) (*ConfigOutput, error) {
			out := &ConfigOutput{}
			out.Body.APIURL = s.Cfg.APIURL.String()
			out.Body.DashboardURL = s.Cfg.DashboardURL.String()
			out.Body.Version = s.Version
			return out, nil
		})
}

type SystemSettings struct {
	AttachmentRetentionDays int    `json:"attachmentRetentionDays" minimum:"1" maximum:"365"`
	HeartbeatURL            string `json:"heartbeatUrl" maxLength:"500" doc:"Pinged every minute; empty turns it off"`
	SystemProject           string `json:"systemProject" readOnly:"true" doc:"Slug of the project that holds system destinations"`
}

func (s *Server) registerSystemSettings(api huma.API) {
	tags := []string{"system"}
	get := func(ctx context.Context) (*struct{ Body SystemSettings }, error) {
		st := s.Svc.Settings(ctx)
		p, err := s.q.GetSystemProject(ctx)
		if err != nil {
			return nil, err
		}
		return &struct{ Body SystemSettings }{SystemSettings{st.AttachmentRetentionDays, st.HeartbeatURL, p.Slug}}, nil
	}
	huma.Register(api, secured(huma.Operation{OperationID: "get-system-settings", Method: "GET", Path: "/system/settings", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*struct{ Body SystemSettings }, error) { return get(ctx) })

	huma.Register(api, secured(huma.Operation{OperationID: "update-system-settings", Method: "PUT", Path: "/system/settings", Tags: tags}),
		func(ctx context.Context, in *struct{ Body SystemSettings }) (*struct{ Body SystemSettings }, error) {
			u := strings.TrimSpace(in.Body.HeartbeatURL)
			if u != "" {
				pu, err := url.Parse(u)
				if err != nil || (pu.Scheme != "https" && pu.Scheme != "http") || pu.Host == "" {
					return nil, huma.Error422UnprocessableEntity("Heartbeat URL must be an http(s) URL")
				}
			}
			if err := s.Svc.SaveSettings(ctx, pipeline.Settings{AttachmentRetentionDays: in.Body.AttachmentRetentionDays, HeartbeatURL: u}); err != nil {
				return nil, err
			}
			s.audit(ctx, "settings.update", "system", "", map[string]any{"attachmentRetentionDays": in.Body.AttachmentRetentionDays, "heartbeat": u != ""})
			return get(ctx)
		})

	huma.Register(api, secured(huma.Operation{OperationID: "test-system-alert", Method: "POST", Path: "/system/test", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*struct{ Body pipeline.IngestResult }, error) {
			res, err := s.Svc.RaiseSystemAlert(ctx, pipeline.SystemAlert{
				Level: "info", Subject: "Raven system alerts work", Message: "This is how Raven will tell you when a connection goes down.",
				DedupeKey: "system-test-" + newID().String(),
			})
			if errors.Is(err, pipeline.ErrNoSystemDestinations) {
				return nil, huma.Error422UnprocessableEntity("Add a system destination first")
			} else if err != nil {
				return nil, ingestErr(err)
			}
			return &struct{ Body pipeline.IngestResult }{*res}, nil
		})
}
