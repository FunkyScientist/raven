package admin

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/pipeline"
)

type Destination struct {
	ID               uuid.UUID      `json:"id"`
	Slug             string         `json:"slug"`
	Name             string         `json:"name"`
	ConnectionID     uuid.UUID      `json:"connectionId"`
	ConnectionKind   string         `json:"connectionKind"`
	ConnectionName   string         `json:"connectionName"`
	ConnectionStatus string         `json:"connectionStatus"`
	Target           map[string]any `json:"target"`
	IsDefault        bool           `json:"isDefault"`
	MinLevel         string         `json:"minLevel" enum:"info,warning,critical"`
	Enabled          bool           `json:"enabled"`
	CreatedAt        time.Time      `json:"createdAt"`
}

type DestinationInput struct {
	ConnectionID uuid.UUID      `json:"connectionId"`
	Name         string         `json:"name" minLength:"1" maxLength:"80"`
	Slug         string         `json:"slug,omitempty" maxLength:"48"`
	Target       map[string]any `json:"target,omitempty"`
	IsDefault    bool           `json:"isDefault"`
	MinLevel     string         `json:"minLevel,omitempty" enum:"info,warning,critical"`
}

type DestinationPatch struct {
	Name      *string        `json:"name,omitempty" minLength:"1" maxLength:"80"`
	Slug      *string        `json:"slug,omitempty" maxLength:"48"`
	Target    map[string]any `json:"target,omitempty"`
	IsDefault *bool          `json:"isDefault,omitempty"`
	MinLevel  *string        `json:"minLevel,omitempty" enum:"info,warning,critical"`
	Enabled   *bool          `json:"enabled,omitempty"`
}

type DestRef struct {
	Project string    `path:"project" doc:"Project ID or slug"`
	DestID  uuid.UUID `path:"destId"`
}

type RuleRef struct {
	Project string    `path:"project" doc:"Project ID or slug"`
	RuleID  uuid.UUID `path:"ruleId"`
}

type Rule struct {
	ID             uuid.UUID   `json:"id"`
	Name           string      `json:"name"`
	Priority       int32       `json:"priority"`
	MatchLevels    []string    `json:"matchLevels"`
	MatchTags      []string    `json:"matchTags"`
	Stop           bool        `json:"stop"`
	Enabled        bool        `json:"enabled"`
	DestinationIDs []uuid.UUID `json:"destinationIds"`
}

type RuleInput struct {
	Name           string      `json:"name" minLength:"1" maxLength:"80"`
	MatchLevels    []string    `json:"matchLevels"`
	MatchTags      []string    `json:"matchTags"`
	Stop           bool        `json:"stop"`
	Enabled        bool        `json:"enabled"`
	DestinationIDs []uuid.UUID `json:"destinationIds" minItems:"1"`
}

func (s *Server) destinationOut(ctx context.Context, d gen.Destination) (Destination, error) {
	c, err := s.q.GetConnection(ctx, d.ConnectionID)
	if err != nil {
		return Destination{}, err
	}
	out := Destination{ID: d.ID, Slug: d.Slug, Name: d.Name, ConnectionID: d.ConnectionID, ConnectionKind: string(c.Kind),
		ConnectionName: c.Name, ConnectionStatus: string(c.Status), IsDefault: d.IsDefault, MinLevel: string(d.MinLevel),
		Enabled: d.Enabled, CreatedAt: d.CreatedAt, Target: map[string]any{}}
	_ = json.Unmarshal(d.Target, &out.Target)
	return out, nil
}

func (s *Server) validateTarget(c gen.Connection, target json.RawMessage) error {
	prov, err := s.Svc.Providers.Get(core.Kind(c.Kind))
	if err != nil {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	if err := prov.ValidateTarget(target); err != nil {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	return nil
}

func validLevels(ls []string) error {
	for _, l := range ls {
		if !core.Level(l).Valid() {
			return huma.Error422UnprocessableEntity("unknown level " + l)
		}
	}
	return nil
}

func cleanTags(ts []string) []string {
	out := []string{}
	for _, t := range ts {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (s *Server) registerDestinations(api huma.API) {
	tags := []string{"destinations"}

	huma.Register(api, secured(huma.Operation{OperationID: "list-destinations", Method: "GET", Path: "/projects/{project}/destinations", Tags: tags}),
		func(ctx context.Context, in *ProjectRef) (*struct{ Body []Destination }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			rows, err := s.q.ListDestinations(ctx, p.ID)
			if err != nil {
				return nil, err
			}
			out := make([]Destination, 0, len(rows))
			for _, r := range rows {
				d := Destination{ID: r.ID, Slug: r.Slug, Name: r.Name, ConnectionID: r.ConnectionID, ConnectionKind: string(r.ConnectionKind),
					ConnectionName: r.ConnectionName, ConnectionStatus: string(r.ConnectionStatus), IsDefault: r.IsDefault,
					MinLevel: string(r.MinLevel), Enabled: r.Enabled, CreatedAt: r.CreatedAt, Target: map[string]any{}}
				_ = json.Unmarshal(r.Target, &d.Target)
				out = append(out, d)
			}
			return &struct{ Body []Destination }{out}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "create-destination", Method: "POST", Path: "/projects/{project}/destinations", Tags: tags, DefaultStatus: 201}),
		func(ctx context.Context, in *struct {
			ProjectRef
			Body DestinationInput
		}) (*struct{ Body Destination }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			b := in.Body
			c, err := s.connection(ctx, b.ConnectionID)
			if err != nil {
				return nil, err
			}
			target := marshalMap(b.Target)
			if err := s.validateTarget(c, target); err != nil {
				return nil, err
			}
			slug := b.Slug
			if slug == "" {
				slug = slugify(b.Name)
			}
			if slug == "" {
				slug = string(c.Kind) + "-" + strings.ReplaceAll(newID().String(), "-", "")[26:]
			}
			if !slugRE.MatchString(slug) {
				return nil, huma.Error422UnprocessableEntity("Slug can only use lowercase letters, numbers and dashes")
			}
			lvl := b.MinLevel
			if lvl == "" {
				lvl = "info"
			}
			d, err := s.q.CreateDestination(ctx, gen.CreateDestinationParams{
				ID: newID(), ProjectID: p.ID, ConnectionID: c.ID, Slug: slug, Name: strings.TrimSpace(b.Name),
				Target: target, IsDefault: b.IsDefault, MinLevel: gen.AlertLevel(lvl), Enabled: true,
			})
			if isUnique(err) {
				return nil, huma.Error409Conflict("A destination with slug \"" + slug + "\" already exists in this project")
			} else if err != nil {
				return nil, err
			}
			s.audit(ctx, "destination.create", "destination", d.ID.String(), map[string]any{"project": p.Slug, "slug": d.Slug, "connection": c.Name})
			out, err := s.destinationOut(ctx, d)
			return &struct{ Body Destination }{out}, err
		})

	huma.Register(api, secured(huma.Operation{OperationID: "update-destination", Method: "PATCH", Path: "/projects/{project}/destinations/{destId}", Tags: tags}),
		func(ctx context.Context, in *struct {
			DestRef
			Body DestinationPatch
		}) (*struct{ Body Destination }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			d, err := s.q.GetDestination(ctx, in.DestID)
			if err != nil || d.ProjectID != p.ID {
				return nil, huma.Error404NotFound("Destination not found")
			}
			b := in.Body
			arg := gen.UpdateDestinationParams{ID: d.ID, ProjectID: p.ID, Name: d.Name, Target: d.Target, IsDefault: d.IsDefault, MinLevel: d.MinLevel, Enabled: d.Enabled, Slug: d.Slug}
			set(&arg.Name, b.Name)
			set(&arg.IsDefault, b.IsDefault)
			set(&arg.Enabled, b.Enabled)
			if b.Slug != nil {
				if !slugRE.MatchString(*b.Slug) {
					return nil, huma.Error422UnprocessableEntity("Slug can only use lowercase letters, numbers and dashes")
				}
				arg.Slug = *b.Slug
			}
			if b.MinLevel != nil {
				arg.MinLevel = gen.AlertLevel(*b.MinLevel)
			}
			if b.Target != nil {
				c, err := s.connection(ctx, d.ConnectionID)
				if err != nil {
					return nil, err
				}
				arg.Target = marshalMap(b.Target)
				if err := s.validateTarget(c, arg.Target); err != nil {
					return nil, err
				}
			}
			nd, err := s.q.UpdateDestination(ctx, arg)
			if isUnique(err) {
				return nil, huma.Error409Conflict("That slug is already used in this project")
			} else if err != nil {
				return nil, err
			}
			s.audit(ctx, "destination.update", "destination", d.ID.String(), map[string]any{"project": p.Slug, "slug": nd.Slug})
			out, err := s.destinationOut(ctx, nd)
			return &struct{ Body Destination }{out}, err
		})

	huma.Register(api, secured(huma.Operation{OperationID: "delete-destination", Method: "DELETE", Path: "/projects/{project}/destinations/{destId}", Tags: tags, DefaultStatus: 204}),
		func(ctx context.Context, in *DestRef) (*Empty, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			n, err := s.q.DeleteDestination(ctx, gen.DeleteDestinationParams{ID: in.DestID, ProjectID: p.ID})
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, huma.Error404NotFound("Destination not found")
			}
			s.audit(ctx, "destination.delete", "destination", in.DestID.String(), map[string]any{"project": p.Slug})
			return &Empty{}, nil
		})

	// --- routing rules ---

	toRule := func(r gen.ListRulesRow) Rule {
		lv := make([]string, len(r.MatchLevels))
		for i, l := range r.MatchLevels {
			lv[i] = string(l)
		}
		return Rule{ID: r.ID, Name: r.Name, Priority: r.Priority, MatchLevels: lv, MatchTags: r.MatchTags, Stop: r.Stop, Enabled: r.Enabled, DestinationIDs: r.DestinationIds}
	}

	listRules := func(ctx context.Context, p gen.Project) ([]Rule, error) {
		rows, err := s.q.ListRules(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		out := make([]Rule, 0, len(rows))
		for _, r := range rows {
			out = append(out, toRule(r))
		}
		return out, nil
	}

	huma.Register(api, secured(huma.Operation{OperationID: "list-rules", Method: "GET", Path: "/projects/{project}/rules", Tags: tags}),
		func(ctx context.Context, in *ProjectRef) (*struct{ Body []Rule }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			out, err := listRules(ctx, p)
			return &struct{ Body []Rule }{out}, err
		})

	saveRule := func(ctx context.Context, tx pgx.Tx, p gen.Project, id uuid.UUID, b RuleInput, create bool) error {
		q := s.q.WithTx(tx)
		levels := make([]gen.AlertLevel, len(b.MatchLevels))
		for i, l := range b.MatchLevels {
			levels[i] = gen.AlertLevel(l)
		}
		if create {
			rules, err := q.ListRules(ctx, p.ID)
			if err != nil {
				return err
			}
			prio := int32(10)
			if len(rules) > 0 {
				prio = rules[len(rules)-1].Priority + 10
			}
			if _, err := q.CreateRule(ctx, gen.CreateRuleParams{ID: id, ProjectID: p.ID, Name: b.Name, Priority: prio,
				MatchLevels: levels, MatchTags: cleanTags(b.MatchTags), Stop: b.Stop, Enabled: b.Enabled}); err != nil {
				return err
			}
		} else {
			cur, err := q.ListRules(ctx, p.ID)
			if err != nil {
				return err
			}
			var prio int32 = -1
			for _, r := range cur {
				if r.ID == id {
					prio = r.Priority
				}
			}
			if prio < 0 {
				return huma.Error404NotFound("Rule not found")
			}
			if _, err := q.UpdateRule(ctx, gen.UpdateRuleParams{ID: id, ProjectID: p.ID, Name: b.Name, Priority: prio,
				MatchLevels: levels, MatchTags: cleanTags(b.MatchTags), Stop: b.Stop, Enabled: b.Enabled}); err != nil {
				return err
			}
			if err := q.ClearRuleDestinations(ctx, id); err != nil {
				return err
			}
		}
		for _, did := range b.DestinationIDs {
			d, err := q.GetDestination(ctx, did)
			if err != nil || d.ProjectID != p.ID {
				return huma.Error422UnprocessableEntity("Unknown destination in rule")
			}
			if err := q.AddRuleDestination(ctx, gen.AddRuleDestinationParams{RuleID: id, DestinationID: did}); err != nil {
				return err
			}
		}
		return nil
	}

	huma.Register(api, secured(huma.Operation{OperationID: "create-rule", Method: "POST", Path: "/projects/{project}/rules", Tags: tags, DefaultStatus: 201}),
		func(ctx context.Context, in *struct {
			ProjectRef
			Body RuleInput
		}) (*struct{ Body []Rule }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			if err := validLevels(in.Body.MatchLevels); err != nil {
				return nil, err
			}
			id := newID()
			if err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error { return saveRule(ctx, tx, p, id, in.Body, true) }); err != nil {
				return nil, err
			}
			s.audit(ctx, "rule.create", "rule", id.String(), map[string]any{"project": p.Slug, "name": in.Body.Name})
			out, err := listRules(ctx, p)
			return &struct{ Body []Rule }{out}, err
		})

	huma.Register(api, secured(huma.Operation{OperationID: "update-rule", Method: "PUT", Path: "/projects/{project}/rules/{ruleId}", Tags: tags}),
		func(ctx context.Context, in *struct {
			RuleRef
			Body RuleInput
		}) (*struct{ Body []Rule }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			if err := validLevels(in.Body.MatchLevels); err != nil {
				return nil, err
			}
			if err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error { return saveRule(ctx, tx, p, in.RuleID, in.Body, false) }); err != nil {
				return nil, err
			}
			s.audit(ctx, "rule.update", "rule", in.RuleID.String(), map[string]any{"project": p.Slug, "name": in.Body.Name})
			out, err := listRules(ctx, p)
			return &struct{ Body []Rule }{out}, err
		})

	huma.Register(api, secured(huma.Operation{OperationID: "delete-rule", Method: "DELETE", Path: "/projects/{project}/rules/{ruleId}", Tags: tags, DefaultStatus: 204}),
		func(ctx context.Context, in *RuleRef) (*Empty, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			n, err := s.q.DeleteRule(ctx, gen.DeleteRuleParams{ID: in.RuleID, ProjectID: p.ID})
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, huma.Error404NotFound("Rule not found")
			}
			s.audit(ctx, "rule.delete", "rule", in.RuleID.String(), map[string]any{"project": p.Slug})
			return &Empty{}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "reorder-rules", Method: "PUT", Path: "/projects/{project}/rules-order", Tags: tags}),
		func(ctx context.Context, in *struct {
			ProjectRef
			Body struct {
				IDs []uuid.UUID `json:"ids"`
			}
		}) (*struct{ Body []Rule }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
				q := s.q.WithTx(tx)
				for i, id := range in.Body.IDs {
					if err := q.SetRulePriority(ctx, gen.SetRulePriorityParams{ID: id, ProjectID: p.ID, Priority: int32((i + 1) * 10)}); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			s.audit(ctx, "rule.reorder", "project", p.ID.String(), map[string]any{"project": p.Slug})
			out, err := listRules(ctx, p)
			return &struct{ Body []Rule }{out}, err
		})

	// --- send test ---

	type testIn struct {
		ProjectRef
		Body struct {
			Level        string            `json:"level" enum:"info,warning,critical"`
			Subject      string            `json:"subject,omitempty" maxLength:"300"`
			Message      string            `json:"message" minLength:"1"`
			Format       string            `json:"format,omitempty" enum:"text,markdown,html"`
			Tags         []string          `json:"tags,omitempty"`
			Destinations []string          `json:"destinations,omitempty" doc:"Destination slugs; empty uses normal routing"`
			Metadata     map[string]string `json:"metadata,omitempty"`
		}
	}
	huma.Register(api, secured(huma.Operation{OperationID: "send-test", Method: "POST", Path: "/projects/{project}/test", Tags: tags}),
		func(ctx context.Context, in *testIn) (*struct{ Body pipeline.IngestResult }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			meta := map[string]any{}
			for k, v := range in.Body.Metadata {
				meta[k] = v
			}
			res, err := s.Svc.Ingest(ctx, pipeline.IngestInput{
				Project: p, Level: in.Body.Level, Subject: in.Body.Subject, Message: in.Body.Message, Format: in.Body.Format,
				Tags: in.Body.Tags, Destinations: in.Body.Destinations, Metadata: meta, IsTest: true,
			})
			if err != nil {
				return nil, ingestErr(err)
			}
			s.audit(ctx, "project.test", "project", p.ID.String(), map[string]any{"project": p.Slug, "alert": res.AlertID})
			return &struct{ Body pipeline.IngestResult }{*res}, nil
		})
}

func ingestErr(err error) error {
	if ie, ok := err.(*pipeline.IngestError); ok {
		return huma.NewError(ie.Status, ie.Message)
	}
	return err
}
