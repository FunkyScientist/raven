package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/FunkyScientist/raven/internal/auth"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/httpx"
)

// waUser adapts an admin to webauthn.User.
type waUser struct {
	admin gen.Admin
	creds []webauthn.Credential
}

func (u waUser) WebAuthnID() []byte                         { return u.admin.ID[:] }
func (u waUser) WebAuthnName() string                       { return u.admin.Email }
func (u waUser) WebAuthnDisplayName() string                { return u.admin.Email }
func (u waUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

var (
	waOnce sync.Once
	waInst *webauthn.WebAuthn
	waErr  error
)

func (s *Server) webauthn() (*webauthn.WebAuthn, error) {
	waOnce.Do(func() {
		u := s.Cfg.DashboardURL
		waInst, waErr = webauthn.New(&webauthn.Config{
			RPDisplayName: "Raven",
			RPID:          u.Hostname(),
			RPOrigins:     []string{u.Scheme + "://" + u.Host},
		})
	})
	if waErr != nil {
		return nil, huma.Error500InternalServerError("passkeys are misconfigured: check RAVEN_DASHBOARD_URL", waErr)
	}
	return waInst, nil
}

func (s *Server) loadUser(ctx context.Context, adminID uuid.UUID) (waUser, []gen.WebauthnCredential, error) {
	a, err := s.q.GetAdmin(ctx, adminID)
	if err != nil {
		return waUser{}, nil, err
	}
	rows, err := s.q.ListPasskeys(ctx, adminID)
	if err != nil {
		return waUser{}, nil, err
	}
	u := waUser{admin: a}
	for _, r := range rows {
		var c webauthn.Credential
		if err := json.Unmarshal(r.Data, &c); err == nil && len(c.ID) > 0 {
			u.creds = append(u.creds, c)
		}
	}
	return u, rows, nil
}

func (s *Server) saveChallenge(ctx context.Context, adminID *uuid.UUID, kind string, sd *webauthn.SessionData) (uuid.UUID, error) {
	b, _ := json.Marshal(sd)
	id := newID()
	return id, s.q.CreateChallenge(ctx, gen.CreateChallengeParams{ID: id, AdminID: adminID, Kind: kind, Session: b})
}

func (s *Server) takeChallenge(ctx context.Context, id uuid.UUID, kind string) (webauthn.SessionData, *uuid.UUID, error) {
	var sd webauthn.SessionData
	ch, err := s.q.TakeChallenge(ctx, gen.TakeChallengeParams{ID: id, Kind: kind})
	if errors.Is(err, pgx.ErrNoRows) {
		return sd, nil, huma.Error400BadRequest("This passkey request expired. Try again.")
	} else if err != nil {
		return sd, nil, err
	}
	if err := json.Unmarshal(ch.Session, &sd); err != nil {
		return sd, nil, err
	}
	return sd, ch.AdminID, nil
}

type Passkey struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	CreatedAt      time.Time  `json:"createdAt"`
	LastUsedAt     *time.Time `json:"lastUsedAt,omitempty"`
	BackupEligible bool       `json:"synced" doc:"Synced passkey (e.g. iCloud Keychain, Google Password Manager)"`
}

type ChallengeOut struct {
	Body struct {
		ChallengeID uuid.UUID `json:"challengeId"`
		Options     any       `json:"options" doc:"Pass options.publicKey to the browser WebAuthn API"`
	}
}

type PasskeyFinish struct {
	ChallengeID uuid.UUID       `json:"challengeId"`
	Credential  json.RawMessage `json:"credential"`
}

func (s *Server) registerPasskeys(api huma.API) {
	tags := []string{"auth"}

	huma.Register(api, secured(huma.Operation{OperationID: "list-passkeys", Method: "GET", Path: "/auth/passkeys", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*struct{ Body []Passkey }, error) {
			rows, err := s.q.ListPasskeys(ctx, sessionFrom(ctx).AdminID)
			if err != nil {
				return nil, err
			}
			out := make([]Passkey, 0, len(rows))
			for _, r := range rows {
				out = append(out, Passkey{r.ID, r.Name, r.CreatedAt, r.LastUsedAt, r.BackupEligible})
			}
			return &struct{ Body []Passkey }{out}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "passkey-register-begin", Method: "POST", Path: "/auth/passkeys/register/begin", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*ChallengeOut, error) {
			wa, err := s.webauthn()
			if err != nil {
				return nil, err
			}
			sess := sessionFrom(ctx)
			u, _, err := s.loadUser(ctx, sess.AdminID)
			if err != nil {
				return nil, err
			}
			var exclude []protocol.CredentialDescriptor
			for _, c := range u.creds {
				exclude = append(exclude, c.Descriptor())
			}
			opts, sd, err := wa.BeginRegistration(u,
				webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
				webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
					ResidentKey: protocol.ResidentKeyRequirementRequired, RequireResidentKey: protocol.ResidentKeyRequired(),
					UserVerification: protocol.VerificationRequired,
				}),
				webauthn.WithExclusions(exclude),
			)
			if err != nil {
				return nil, err
			}
			id, err := s.saveChallenge(ctx, &sess.AdminID, "register", sd)
			if err != nil {
				return nil, err
			}
			out := &ChallengeOut{}
			out.Body.ChallengeID, out.Body.Options = id, opts
			return out, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "passkey-register-finish", Method: "POST", Path: "/auth/passkeys/register/finish", Tags: tags, DefaultStatus: 201}),
		func(ctx context.Context, in *struct {
			Body struct {
				ChallengeID uuid.UUID       `json:"challengeId"`
				Credential  json.RawMessage `json:"credential"`
				Name        string          `json:"name" maxLength:"60"`
			}
		}) (*struct{ Body Passkey }, error) {
			wa, err := s.webauthn()
			if err != nil {
				return nil, err
			}
			sess := sessionFrom(ctx)
			sd, owner, err := s.takeChallenge(ctx, in.Body.ChallengeID, "register")
			if err != nil {
				return nil, err
			}
			if owner == nil || *owner != sess.AdminID {
				return nil, huma.Error403Forbidden("This passkey request belongs to another session")
			}
			parsed, err := protocol.ParseCredentialCreationResponseBytes(in.Body.Credential)
			if err != nil {
				return nil, huma.Error400BadRequest("The browser sent an invalid passkey response")
			}
			u, _, err := s.loadUser(ctx, sess.AdminID)
			if err != nil {
				return nil, err
			}
			cred, err := wa.CreateCredential(u, sd, parsed)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("Passkey couldn't be verified: " + err.Error())
			}
			name := strings.TrimSpace(in.Body.Name)
			if name == "" {
				name = "Passkey"
			}
			transports := make([]string, 0, len(cred.Transport))
			for _, t := range cred.Transport {
				transports = append(transports, string(t))
			}
			data, _ := json.Marshal(cred)
			row, err := s.q.CreatePasskey(ctx, gen.CreatePasskeyParams{
				ID: newID(), AdminID: sess.AdminID, CredentialID: cred.ID, PublicKey: cred.PublicKey,
				AttestationType: cred.AttestationType, Aaguid: cred.Authenticator.AAGUID, SignCount: int64(cred.Authenticator.SignCount),
				Transports: transports, BackupEligible: cred.Flags.BackupEligible, BackupState: cred.Flags.BackupState, Name: name, Data: data,
			})
			if isUnique(err) {
				return nil, huma.Error409Conflict("This passkey is already registered")
			} else if err != nil {
				return nil, err
			}
			_, _ = s.q.DeleteOtherSessions(ctx, gen.DeleteOtherSessionsParams{AdminID: sess.AdminID, ID: sess.ID})
			s.audit(ctx, "passkey.add", "passkey", row.ID.String(), map[string]any{"name": name})
			return &struct{ Body Passkey }{Passkey{row.ID, row.Name, row.CreatedAt, nil, row.BackupEligible}}, nil
		})

	type PkRef struct {
		ID uuid.UUID `path:"id"`
	}
	huma.Register(api, secured(huma.Operation{OperationID: "rename-passkey", Method: "PATCH", Path: "/auth/passkeys/{id}", Tags: tags}),
		func(ctx context.Context, in *struct {
			PkRef
			Body struct {
				Name string `json:"name" minLength:"1" maxLength:"60"`
			}
		}) (*Empty, error) {
			n, err := s.q.RenamePasskey(ctx, gen.RenamePasskeyParams{ID: in.ID, AdminID: sessionFrom(ctx).AdminID, Name: strings.TrimSpace(in.Body.Name)})
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, huma.Error404NotFound("Passkey not found")
			}
			return &Empty{}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "delete-passkey", Method: "DELETE", Path: "/auth/passkeys/{id}", Tags: tags, DefaultStatus: 204}),
		func(ctx context.Context, in *PkRef) (*Empty, error) {
			sess := sessionFrom(ctx)
			a, err := s.q.GetAdmin(ctx, sess.AdminID)
			if err != nil {
				return nil, err
			}
			n, err := s.q.CountPasskeys(ctx, sess.AdminID)
			if err != nil {
				return nil, err
			}
			if a.LoginMode == "passkey_only" && n <= 2 {
				return nil, huma.Error422UnprocessableEntity("Passkey-only sign-in needs at least 2 passkeys. Change the sign-in method first.")
			}
			if a.LoginMode == "password_and_passkey" && n <= 1 {
				return nil, huma.Error422UnprocessableEntity("Your sign-in method requires a passkey. Change it first.")
			}
			if rows, err := s.q.DeletePasskey(ctx, gen.DeletePasskeyParams{ID: in.ID, AdminID: sess.AdminID}); err != nil {
				return nil, err
			} else if rows == 0 {
				return nil, huma.Error404NotFound("Passkey not found")
			}
			_, _ = s.q.DeleteOtherSessions(ctx, gen.DeleteOtherSessionsParams{AdminID: sess.AdminID, ID: sess.ID})
			s.audit(ctx, "passkey.remove", "passkey", in.ID.String(), nil)
			return &Empty{}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "set-login-mode", Method: "PUT", Path: "/auth/login-mode", Tags: tags}),
		func(ctx context.Context, in *struct {
			Body struct {
				Mode string `json:"mode" enum:"password_or_passkey,passkey_only,password_and_passkey"`
			}
		}) (*Empty, error) {
			sess := sessionFrom(ctx)
			n, err := s.q.CountPasskeys(ctx, sess.AdminID)
			if err != nil {
				return nil, err
			}
			switch {
			case in.Body.Mode == "passkey_only" && n < 2:
				return nil, huma.Error422UnprocessableEntity("Add at least 2 passkeys first, so losing one device doesn't lock you out.")
			case in.Body.Mode == "password_and_passkey" && n < 1:
				return nil, huma.Error422UnprocessableEntity("Add a passkey first.")
			}
			if err := s.q.UpdateAdminLoginMode(ctx, gen.UpdateAdminLoginModeParams{ID: sess.AdminID, LoginMode: in.Body.Mode}); err != nil {
				return nil, err
			}
			s.audit(ctx, "login_mode.change", "admin", sess.AdminID.String(), map[string]any{"mode": in.Body.Mode})
			return &Empty{}, nil
		})

	// --- passkey sign-in (public; also completes the needs_passkey stage) ---

	huma.Register(api, public(huma.Operation{OperationID: "passkey-login-begin", Method: "POST", Path: "/auth/passkey/login/begin", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*ChallengeOut, error) {
			wa, err := s.webauthn()
			if err != nil {
				return nil, err
			}
			opts, sd, err := wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
			if err != nil {
				return nil, err
			}
			id, err := s.saveChallenge(ctx, nil, "login", sd)
			if err != nil {
				return nil, err
			}
			out := &ChallengeOut{}
			out.Body.ChallengeID, out.Body.Options = id, opts
			return out, nil
		})

	huma.Register(api, public(huma.Operation{OperationID: "passkey-login-finish", Method: "POST", Path: "/auth/passkey/login/finish", Tags: tags}),
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      PasskeyFinish
		}) (*CookieOutput, error) {
			wa, err := s.webauthn()
			if err != nil {
				return nil, err
			}
			ip := httpx.ClientIP(ctx)
			if ip.IsValid() {
				if n, err := s.q.CountFailedByIP(ctx, ip); err == nil && n >= auth.MaxFailuresPerIP {
					return nil, huma.Error429TooManyRequests("Too many attempts. Try again in a few minutes.")
				}
			}
			fail := func(msg string) error {
				s.recordPasskeyFailure(ctx, ip)
				return huma.Error401Unauthorized(msg)
			}
			sd, _, err := s.takeChallenge(ctx, in.Body.ChallengeID, "login")
			if err != nil {
				return nil, err
			}
			parsed, err := protocol.ParseCredentialRequestResponseBytes(in.Body.Credential)
			if err != nil {
				return nil, fail("The browser sent an invalid passkey response")
			}
			var row gen.WebauthnCredential
			handler := func(rawID, userHandle []byte) (webauthn.User, error) {
				id, err := uuid.FromBytes(userHandle)
				if err != nil {
					return nil, errors.New("unknown passkey")
				}
				u, _, err := s.loadUser(ctx, id)
				if err != nil {
					return nil, errors.New("unknown passkey")
				}
				if row, err = s.q.GetPasskeyByCredentialID(ctx, rawID); err != nil || row.AdminID != id {
					return nil, errors.New("unknown passkey")
				}
				return u, nil
			}
			user, cred, err := wa.ValidatePasskeyLogin(handler, sd, parsed)
			if err != nil {
				return nil, fail("That passkey isn't registered here, or it couldn't be verified.")
			}
			adminID := user.(waUser).admin.ID
			if cur := sessionFrom(ctx); cur != nil && cur.Stage == "needs_passkey" && cur.AdminID != adminID {
				return nil, fail("That passkey belongs to a different account.")
			}
			data, _ := json.Marshal(cred)
			_ = s.q.TouchPasskey(ctx, gen.TouchPasskeyParams{ID: row.ID, SignCount: int64(cred.Authenticator.SignCount), BackupState: cred.Flags.BackupState, Data: data})
			email := user.WebAuthnName()
			s.recordAttempt(ctx, ip, email, true)
			s.auditAs(ctx, &adminID, "login.success", "admin", adminID.String(), map[string]any{"method": "passkey", "passkey": row.Name})
			return s.startSession(ctx, adminID, "full", in.UserAgent)
		})
}

func (s *Server) recordPasskeyFailure(ctx context.Context, ip netip.Addr) {
	if !ip.IsValid() {
		ip = netip.IPv4Unspecified()
	}
	_ = s.q.RecordLoginAttempt(ctx, gen.RecordLoginAttemptParams{Ip: ip, Success: false})
	s.auditAs(ctx, nil, "login.failed", "admin", "", map[string]any{"method": "passkey"})
}
