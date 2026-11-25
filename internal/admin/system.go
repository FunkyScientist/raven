package admin

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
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
