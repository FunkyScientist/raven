package admin

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/FunkyScientist/raven/internal/auth"
	"github.com/FunkyScientist/raven/internal/db/gen"
)

type Project struct {
	ID                    uuid.UUID  `json:"id"`
	Slug                  string     `json:"slug"`
	Name                  string     `json:"name"`
	Description           string     `json:"description"`
	Enabled               bool       `json:"enabled"`
	IsSystem              bool       `json:"isSystem"`
	QueueWhenDisconnected bool       `json:"queueWhenDisconnected"`
	MaxAlertAgeSeconds    *int32     `json:"maxAlertAgeSeconds"`
	DigestOnReconnect     bool       `json:"digestOnReconnect"`
	DigestThreshold       int32      `json:"digestThreshold"`
	DedupeWindowSeconds   int32      `json:"dedupeWindowSeconds"`
	RateLimitPerMinute    int32      `json:"rateLimitPerMinute"`
	DefaultFormat         string     `json:"defaultFormat" enum:"text,markdown,html"`
	RetentionDays         int32      `json:"retentionDays"`
	CreatedAt             time.Time  `json:"createdAt"`
	LastAlertAt           *time.Time `json:"lastAlertAt,omitempty"`
	Alerts24h             int64      `json:"alerts24h"`
	DestinationCount      int64      `json:"destinationCount"`
}

func toProject(p gen.Project) Project {
	return Project{
		ID: p.ID, Slug: p.Slug, Name: p.Name, Description: p.Description, Enabled: p.Enabled, IsSystem: p.IsSystem,
		QueueWhenDisconnected: p.QueueWhenDisconnected, MaxAlertAgeSeconds: p.MaxAlertAgeSeconds,
		DigestOnReconnect: p.DigestOnReconnect, DigestThreshold: p.DigestThreshold,
		DedupeWindowSeconds: p.DedupeWindowSeconds, RateLimitPerMinute: p.RateLimitPerMinute,
		DefaultFormat: string(p.DefaultFormat), RetentionDays: p.RetentionDays, CreatedAt: p.CreatedAt,
	}
}

type APIKey struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
}

type ProjectRef struct {
	Project string `path:"project" doc:"Project ID or slug"`
}

type ProjectPatch struct {
	Name                  *string `json:"name,omitempty" minLength:"1" maxLength:"80"`
	Description           *string `json:"description,omitempty" maxLength:"500"`
	Enabled               *bool   `json:"enabled,omitempty"`
	QueueWhenDisconnected *bool   `json:"queueWhenDisconnected,omitempty"`
	MaxAlertAgeSeconds    *int32  `json:"maxAlertAgeSeconds,omitempty" minimum:"0" doc:"0 = never expire"`
	DigestOnReconnect     *bool   `json:"digestOnReconnect,omitempty"`
	DigestThreshold       *int32  `json:"digestThreshold,omitempty" minimum:"2" maximum:"1000"`
	DedupeWindowSeconds   *int32  `json:"dedupeWindowSeconds,omitempty" minimum:"0" maximum:"86400"`
	RateLimitPerMinute    *int32  `json:"rateLimitPerMinute,omitempty" minimum:"1" maximum:"10000"`
	DefaultFormat         *string `json:"defaultFormat,omitempty" enum:"text,markdown,html"`
	RetentionDays         *int32  `json:"retentionDays,omitempty" minimum:"1" maximum:"3650"`
}

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if len(out) > 48 {
		out = strings.TrimRight(out[:48], "-")
	}
	return out
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func (s *Server) project(ctx context.Context, ref string) (gen.Project, error) {
	var p gen.Project
	var err error
	if id, perr := uuid.Parse(ref); perr == nil {
		p, err = s.q.GetProject(ctx, id)
	} else {
		p, err = s.q.GetProjectBySlug(ctx, ref)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return p, huma.Error404NotFound("Project not found")
	}
	return p, err
}

func (s *Server) registerProjects(api huma.API) {
	tags := []string{"projects"}

	huma.Register(api, secured(huma.Operation{OperationID: "list-projects", Method: "GET", Path: "/projects", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*struct{ Body []Project }, error) {
			rows, err := s.q.ListProjects(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]Project, 0, len(rows))
			for _, r := range rows {
				p := toProject(gen.Project{
					ID: r.ID, Slug: r.Slug, Name: r.Name, Description: r.Description, Enabled: r.Enabled, IsSystem: r.IsSystem,
					QueueWhenDisconnected: r.QueueWhenDisconnected, MaxAlertAgeSeconds: r.MaxAlertAgeSeconds,
					DigestOnReconnect: r.DigestOnReconnect, DigestThreshold: r.DigestThreshold, DedupeWindowSeconds: r.DedupeWindowSeconds,
					RateLimitPerMinute: r.RateLimitPerMinute, DefaultFormat: r.DefaultFormat, RetentionDays: r.RetentionDays, CreatedAt: r.CreatedAt,
				})
				if r.LastAlertAt.Unix() > 0 {
					t := r.LastAlertAt
					p.LastAlertAt = &t
				}
				p.Alerts24h, p.DestinationCount = r.Alerts24h, r.DestinationCount
				out = append(out, p)
			}
			return &struct{ Body []Project }{out}, nil
		})

	type createIn struct {
		Body struct {
			Name        string `json:"name" minLength:"1" maxLength:"80"`
			Slug        string `json:"slug,omitempty" maxLength:"48"`
			Description string `json:"description,omitempty" maxLength:"500"`
		}
	}
	huma.Register(api, secured(huma.Operation{OperationID: "create-project", Method: "POST", Path: "/projects", Tags: tags, DefaultStatus: 201}),
		func(ctx context.Context, in *createIn) (*struct{ Body Project }, error) {
			slug := in.Body.Slug
			if slug == "" {
				slug = slugify(in.Body.Name)
			}
			if !slugRE.MatchString(slug) {
				return nil, huma.Error422UnprocessableEntity("Slug can only use lowercase letters, numbers and dashes")
			}
			p, err := s.q.CreateProject(ctx, gen.CreateProjectParams{ID: newID(), Slug: slug, Name: strings.TrimSpace(in.Body.Name), Description: in.Body.Description})
			if isUnique(err) {
				return nil, huma.Error409Conflict("A project with slug \"" + slug + "\" already exists")
			} else if err != nil {
				return nil, err
			}
			s.audit(ctx, "project.create", "project", p.ID.String(), map[string]any{"slug": p.Slug})
			return &struct{ Body Project }{toProject(p)}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "get-project", Method: "GET", Path: "/projects/{project}", Tags: tags}),
		func(ctx context.Context, in *ProjectRef) (*struct{ Body Project }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			return &struct{ Body Project }{toProject(p)}, nil
		})

	type patchIn struct {
		ProjectRef
		Body ProjectPatch
	}
	huma.Register(api, secured(huma.Operation{OperationID: "update-project", Method: "PATCH", Path: "/projects/{project}", Tags: tags}),
		func(ctx context.Context, in *patchIn) (*struct{ Body Project }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			b := in.Body
			arg := gen.UpdateProjectParams{
				ID: p.ID, Name: p.Name, Description: p.Description, Enabled: p.Enabled,
				QueueWhenDisconnected: p.QueueWhenDisconnected, MaxAlertAgeSeconds: p.MaxAlertAgeSeconds,
				DigestOnReconnect: p.DigestOnReconnect, DigestThreshold: p.DigestThreshold,
				DedupeWindowSeconds: p.DedupeWindowSeconds, RateLimitPerMinute: p.RateLimitPerMinute,
				DefaultFormat: p.DefaultFormat, RetentionDays: p.RetentionDays,
			}
			set(&arg.Name, b.Name)
			set(&arg.Description, b.Description)
			set(&arg.Enabled, b.Enabled)
			set(&arg.QueueWhenDisconnected, b.QueueWhenDisconnected)
			set(&arg.DigestOnReconnect, b.DigestOnReconnect)
			set(&arg.DigestThreshold, b.DigestThreshold)
			set(&arg.DedupeWindowSeconds, b.DedupeWindowSeconds)
			set(&arg.RateLimitPerMinute, b.RateLimitPerMinute)
			set(&arg.RetentionDays, b.RetentionDays)
			if b.DefaultFormat != nil {
				arg.DefaultFormat = gen.MessageFormat(*b.DefaultFormat)
			}
			if b.MaxAlertAgeSeconds != nil {
				if *b.MaxAlertAgeSeconds == 0 {
					arg.MaxAlertAgeSeconds = nil
				} else {
					arg.MaxAlertAgeSeconds = b.MaxAlertAgeSeconds
				}
			}
			if p.IsSystem && !arg.Enabled {
				return nil, huma.Error422UnprocessableEntity("The system project can't be disabled")
			}
			np, err := s.q.UpdateProject(ctx, arg)
			if err != nil {
				return nil, err
			}
			s.audit(ctx, "project.update", "project", p.ID.String(), map[string]any{"changes": b})
			return &struct{ Body Project }{toProject(np)}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "delete-project", Method: "DELETE", Path: "/projects/{project}", Tags: tags, DefaultStatus: 204}),
		func(ctx context.Context, in *ProjectRef) (*Empty, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			if p.IsSystem {
				return nil, huma.Error422UnprocessableEntity("The system project can't be deleted")
			}
			if err := s.q.DeleteProject(ctx, p.ID); err != nil {
				return nil, err
			}
			s.audit(ctx, "project.delete", "project", p.ID.String(), map[string]any{"slug": p.Slug})
			return &Empty{}, nil
		})

	// --- api keys ---

	huma.Register(api, secured(huma.Operation{OperationID: "list-api-keys", Method: "GET", Path: "/projects/{project}/api-keys", Tags: tags}),
		func(ctx context.Context, in *ProjectRef) (*struct{ Body []APIKey }, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			rows, err := s.q.ListAPIKeys(ctx, p.ID)
			if err != nil {
				return nil, err
			}
			out := make([]APIKey, 0, len(rows))
			for _, k := range rows {
				out = append(out, APIKey{ID: k.ID, Name: k.Name, Prefix: k.Prefix, CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt, RevokedAt: k.RevokedAt})
			}
			return &struct{ Body []APIKey }{out}, nil
		})

	type keyIn struct {
		ProjectRef
		Body struct {
			Name string `json:"name" minLength:"1" maxLength:"60"`
		}
	}
	type keyOut struct {
		Body struct {
			APIKey
			Key string `json:"key" doc:"Full key, shown only once"`
		}
	}
	huma.Register(api, secured(huma.Operation{OperationID: "create-api-key", Method: "POST", Path: "/projects/{project}/api-keys", Tags: tags, DefaultStatus: 201}),
		func(ctx context.Context, in *keyIn) (*keyOut, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			key := auth.NewAPIKey()
			k, err := s.q.CreateAPIKey(ctx, gen.CreateAPIKeyParams{
				ID: newID(), ProjectID: p.ID, Name: strings.TrimSpace(in.Body.Name), Prefix: key[:17], KeyHash: auth.HashToken(key),
			})
			if err != nil {
				return nil, err
			}
			s.audit(ctx, "api_key.create", "api_key", k.ID.String(), map[string]any{"project": p.Slug, "name": k.Name})
			out := &keyOut{}
			out.Body.APIKey = APIKey{ID: k.ID, Name: k.Name, Prefix: k.Prefix, CreatedAt: k.CreatedAt}
			out.Body.Key = key
			return out, nil
		})

	type keyRef struct {
		ProjectRef
		KeyID uuid.UUID `path:"keyId"`
	}
	huma.Register(api, secured(huma.Operation{OperationID: "revoke-api-key", Method: "DELETE", Path: "/projects/{project}/api-keys/{keyId}", Tags: tags, DefaultStatus: 204}),
		func(ctx context.Context, in *keyRef) (*Empty, error) {
			p, err := s.project(ctx, in.Project)
			if err != nil {
				return nil, err
			}
			n, err := s.q.RevokeAPIKey(ctx, gen.RevokeAPIKeyParams{ID: in.KeyID, ProjectID: p.ID})
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, huma.Error404NotFound("API key not found or already revoked")
			}
			s.audit(ctx, "api_key.revoke", "api_key", in.KeyID.String(), map[string]any{"project": p.Slug})
			return &Empty{}, nil
		})
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}
