package admin

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/FunkyScientist/raven/internal/auth"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/httpx"
)

// EnsureSetupToken logs a one-time setup token while no admin exists.
func (s *Server) EnsureSetupToken(ctx context.Context) error {
	n, err := s.q.CountAdmins(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	s.mu.Lock()
	s.setupToken = auth.RandomToken(18)
	tok := s.setupToken
	s.mu.Unlock()
	s.Log.Warn("raven: no admin yet, open the dashboard and use this setup token", "setup_token_value", tok)
	return nil
}

type AuthState struct {
	Body struct {
		SetupRequired bool   `json:"setupRequired"`
		Authenticated bool   `json:"authenticated"`
		Stage         string `json:"stage,omitempty"`
		PasswordLogin bool   `json:"passwordLogin"`
		PasskeyLogin  bool   `json:"passkeyLogin"`
	}
}

type MeOutput struct {
	Body struct {
		ID        uuid.UUID `json:"id"`
		Email     string    `json:"email"`
		LoginMode string    `json:"loginMode"`
		Stage     string    `json:"stage"`
		Passkeys  int       `json:"passkeys"`
	}
}

type CookieOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      struct {
		Stage string `json:"stage"`
	}
}

type LoginInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Email    string `json:"email" format:"email" maxLength:"254"`
		Password string `json:"password" maxLength:"256"`
	}
}

type SetupInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		SetupToken string `json:"setupToken" maxLength:"128"`
		Email      string `json:"email" format:"email" maxLength:"254"`
		Password   string `json:"password" maxLength:"256"`
	}
}

type ChangePasswordInput struct {
	Body struct {
		Current string `json:"current" maxLength:"256"`
		Next    string `json:"next" maxLength:"256"`
	}
}

type SessionInfo struct {
	ID         uuid.UUID `json:"id"`
	Current    bool      `json:"current"`
	IP         string    `json:"ip"`
	UserAgent  string    `json:"userAgent"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
}

type IDPath struct {
	ID uuid.UUID `path:"id"`
}

type Empty struct{}

func (s *Server) registerAuth(api huma.API) {
	tags := []string{"auth"}

	huma.Register(api, public(huma.Operation{OperationID: "auth-state", Method: "GET", Path: "/auth/state", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*AuthState, error) {
			out := &AuthState{}
			n, err := s.q.CountAdmins(ctx)
			if err != nil {
				return nil, err
			}
			out.Body.SetupRequired = n == 0
			out.Body.PasswordLogin, out.Body.PasskeyLogin = true, false
			if n > 0 {
				modes, err := s.loginModes(ctx)
				if err != nil {
					return nil, err
				}
				out.Body.PasswordLogin, out.Body.PasskeyLogin = modes.password, modes.passkey
			}
			if sess := sessionFrom(ctx); sess != nil {
				out.Body.Authenticated = sess.Stage == "full"
				out.Body.Stage = sess.Stage
			}
			return out, nil
		})

	huma.Register(api, public(huma.Operation{OperationID: "auth-setup", Method: "POST", Path: "/auth/setup", Tags: tags}),
		func(ctx context.Context, in *SetupInput) (*CookieOutput, error) {
			n, err := s.q.CountAdmins(ctx)
			if err != nil {
				return nil, err
			}
			if n > 0 {
				return nil, huma.Error403Forbidden("Setup is already complete")
			}
			s.mu.Lock()
			tok := s.setupToken
			s.mu.Unlock()
			if tok == "" || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(in.Body.SetupToken)), []byte(tok)) != 1 {
				return nil, huma.Error403Forbidden("Invalid setup token. Check the server logs for the current token.")
			}
			if err := auth.ValidatePassword(in.Body.Password); err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			hash, err := auth.HashPassword(in.Body.Password)
			if err != nil {
				return nil, err
			}
			admin, err := s.q.CreateAdmin(ctx, gen.CreateAdminParams{ID: newID(), Email: strings.TrimSpace(in.Body.Email), PasswordHash: hash})
			if err != nil {
				return nil, err
			}
			s.mu.Lock()
			s.setupToken = ""
			s.mu.Unlock()
			s.auditAs(ctx, &admin.ID, "admin.setup", "admin", admin.ID.String(), map[string]any{"email": admin.Email})
			return s.startSession(ctx, admin.ID, "full", in.UserAgent)
		})

	huma.Register(api, public(huma.Operation{OperationID: "auth-login", Method: "POST", Path: "/auth/login", Tags: tags}),
		func(ctx context.Context, in *LoginInput) (*CookieOutput, error) {
			ip := httpx.ClientIP(ctx)
			email := strings.TrimSpace(in.Body.Email)
			if ip.IsValid() {
				n, err := s.q.CountFailedByIP(ctx, ip)
				if err != nil {
					return nil, err
				}
				if n >= auth.MaxFailuresPerIP {
					return nil, huma.Error429TooManyRequests("Too many attempts. Try again in a few minutes.")
				}
			}
			rows, err := s.q.RecentAttemptsByEmail(ctx, &email)
			if err != nil {
				return nil, err
			}
			recent := make([]auth.Attempt, len(rows))
			for i, r := range rows {
				recent[i] = auth.Attempt{Success: r.Success, At: r.At}
			}
			if d := auth.AccountDelay(recent, time.Now()); d > 0 {
				return nil, huma.Error429TooManyRequests(fmt.Sprintf("Too many failed attempts. Wait %ds and try again.", int(d.Seconds()+0.99)))
			}

			fail := func(adminID *uuid.UUID) error {
				s.recordAttempt(ctx, ip, email, false)
				s.auditAs(ctx, adminID, "login.failed", "admin", "", map[string]any{"email": email})
				return huma.Error401Unauthorized("Invalid email or password.")
			}

			admin, err := s.q.GetAdminByEmail(ctx, email)
			if errors.Is(err, pgx.ErrNoRows) {
				auth.BurnTime(in.Body.Password)
				return nil, fail(nil)
			} else if err != nil {
				return nil, err
			}
			ok, rehash, err := auth.VerifyPassword(in.Body.Password, admin.PasswordHash)
			if err != nil || !ok {
				return nil, fail(&admin.ID)
			}
			if admin.LoginMode == "passkey_only" {
				return nil, huma.Error403Forbidden("Password sign-in is turned off. Use a passkey.")
			}
			if rehash {
				if h, err := auth.HashPassword(in.Body.Password); err == nil {
					_ = s.q.UpdateAdminPassword(ctx, gen.UpdateAdminPasswordParams{ID: admin.ID, PasswordHash: h})
				}
			}
			s.recordAttempt(ctx, ip, email, true)
			stage := "full"
			if admin.LoginMode == "password_and_passkey" {
				stage = "needs_passkey"
			}
			s.auditAs(ctx, &admin.ID, "login.success", "admin", admin.ID.String(), map[string]any{"method": "password", "stage": stage})
			return s.startSession(ctx, admin.ID, stage, in.UserAgent)
		})

	huma.Register(api, public(huma.Operation{OperationID: "auth-logout", Method: "POST", Path: "/auth/logout", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*CookieOutput, error) {
			if sess := sessionFrom(ctx); sess != nil {
				_ = s.q.DeleteSession(ctx, sess.ID)
			}
			out := &CookieOutput{SetCookie: s.sessionCookie("", -1)}
			out.Body.Stage = "none"
			return out, nil
		})

	huma.Register(api, public(huma.Operation{OperationID: "auth-me", Method: "GET", Path: "/auth/me", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*MeOutput, error) {
			sess := sessionFrom(ctx)
			if sess == nil {
				return nil, huma.Error401Unauthorized("Sign in required")
			}
			a, err := s.q.GetAdmin(ctx, sess.AdminID)
			if err != nil {
				return nil, err
			}
			n, err := s.countPasskeys(ctx, a.ID)
			if err != nil {
				return nil, err
			}
			out := &MeOutput{}
			out.Body.ID, out.Body.Email, out.Body.LoginMode, out.Body.Stage, out.Body.Passkeys = a.ID, a.Email, a.LoginMode, sess.Stage, n
			return out, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "auth-change-password", Method: "POST", Path: "/auth/password", Tags: tags}),
		func(ctx context.Context, in *ChangePasswordInput) (*Empty, error) {
			sess := sessionFrom(ctx)
			a, err := s.q.GetAdmin(ctx, sess.AdminID)
			if err != nil {
				return nil, err
			}
			if ok, _, _ := auth.VerifyPassword(in.Body.Current, a.PasswordHash); !ok {
				return nil, huma.Error422UnprocessableEntity("Current password is incorrect")
			}
			if err := auth.ValidatePassword(in.Body.Next); err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			h, err := auth.HashPassword(in.Body.Next)
			if err != nil {
				return nil, err
			}
			if err := s.q.UpdateAdminPassword(ctx, gen.UpdateAdminPasswordParams{ID: a.ID, PasswordHash: h}); err != nil {
				return nil, err
			}
			_, _ = s.q.DeleteOtherSessions(ctx, gen.DeleteOtherSessionsParams{AdminID: a.ID, ID: sess.ID})
			s.audit(ctx, "password.change", "admin", a.ID.String(), nil)
			return &Empty{}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "auth-sessions", Method: "GET", Path: "/auth/sessions", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*struct{ Body []SessionInfo }, error) {
			sess := sessionFrom(ctx)
			rows, err := s.q.ListSessions(ctx, sess.AdminID)
			if err != nil {
				return nil, err
			}
			out := make([]SessionInfo, 0, len(rows))
			for _, r := range rows {
				ip := ""
				if r.Ip != nil {
					ip = r.Ip.String()
				}
				out = append(out, SessionInfo{ID: r.ID, Current: r.ID == sess.ID, IP: ip, UserAgent: r.UserAgent, CreatedAt: r.CreatedAt, LastSeenAt: r.LastSeenAt})
			}
			return &struct{ Body []SessionInfo }{out}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "auth-revoke-session", Method: "DELETE", Path: "/auth/sessions/{id}", Tags: tags, DefaultStatus: 204}),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			sess := sessionFrom(ctx)
			n, err := s.q.DeleteAdminSession(ctx, gen.DeleteAdminSessionParams{ID: in.ID, AdminID: sess.AdminID})
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, huma.Error404NotFound("Session not found")
			}
			s.audit(ctx, "session.revoke", "session", in.ID.String(), nil)
			return &Empty{}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "auth-revoke-other-sessions", Method: "DELETE", Path: "/auth/sessions", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*struct {
			Body struct {
				Revoked int64 `json:"revoked"`
			}
		}, error) {
			sess := sessionFrom(ctx)
			n, err := s.q.DeleteOtherSessions(ctx, gen.DeleteOtherSessionsParams{AdminID: sess.AdminID, ID: sess.ID})
			if err != nil {
				return nil, err
			}
			s.audit(ctx, "session.revoke_all", "admin", sess.AdminID.String(), map[string]any{"count": n})
			out := &struct {
				Body struct {
					Revoked int64 `json:"revoked"`
				}
			}{}
			out.Body.Revoked = n
			return out, nil
		})
}

type loginModes struct{ password, passkey bool }

func (s *Server) loginModes(ctx context.Context) (loginModes, error) {
	var mode string
	var passkeys int
	err := s.Pool.QueryRow(ctx, `SELECT a.login_mode, (SELECT count(*) FROM webauthn_credentials) FROM admins a ORDER BY created_at LIMIT 1`).Scan(&mode, &passkeys)
	if err != nil {
		return loginModes{}, err
	}
	return loginModes{password: mode != "passkey_only", passkey: passkeys > 0}, nil
}

func (s *Server) countPasskeys(ctx context.Context, adminID uuid.UUID) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM webauthn_credentials WHERE admin_id = $1`, adminID).Scan(&n)
	return n, err
}

func (s *Server) recordAttempt(ctx context.Context, ip netip.Addr, email string, ok bool) {
	if !ip.IsValid() {
		ip = netip.IPv4Unspecified()
	}
	_ = s.q.RecordLoginAttempt(ctx, gen.RecordLoginAttemptParams{Ip: ip, Email: &email, Success: ok})
}

// startSession issues a fresh session token (rotating on every login/stage change).
func (s *Server) startSession(ctx context.Context, adminID uuid.UUID, stage, ua string) (*CookieOutput, error) {
	if old := sessionFrom(ctx); old != nil {
		_ = s.q.DeleteSession(ctx, old.ID)
	}
	tok := auth.RandomToken(32)
	var ip *netip.Addr
	if a := httpx.ClientIP(ctx); a.IsValid() {
		ip = &a
	}
	if len(ua) > 300 {
		ua = ua[:300]
	}
	if _, err := s.q.CreateSession(ctx, gen.CreateSessionParams{
		ID: newID(), TokenHash: auth.HashToken(tok), AdminID: adminID, Stage: stage,
		ExpiresAt: time.Now().Add(sessionLifetime), Ip: ip, UserAgent: ua,
	}); err != nil {
		return nil, err
	}
	out := &CookieOutput{SetCookie: s.sessionCookie(tok, int(sessionLifetime.Seconds()))}
	out.Body.Stage = stage
	return out, nil
}
