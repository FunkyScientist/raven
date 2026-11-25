package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/FunkyScientist/raven/internal/auth"
	"github.com/FunkyScientist/raven/internal/config"
	"github.com/FunkyScientist/raven/internal/crypto"
	"github.com/FunkyScientist/raven/internal/db"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/logx"
)

func adminCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "admin", Short: "Admin accounts, recovery and key rotation"}
	cmd.AddCommand(adminCreateCmd(), resetPasswordCmd(), resetPasskeysCmd(), rotateKeyCmd())
	return cmd
}

func withDB(fn func(ctx context.Context, pool *pgxpool.Pool, q *gen.Queries) error) error {
	url, err := config.LoadDB()
	if err != nil {
		return err
	}
	ctx, cancel := signalCtx()
	defer cancel()
	pool, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, logx.New(os.Stderr, "warn", "text")); err != nil {
		return err
	}
	return fn(ctx, pool, gen.New(pool))
}

// readPassword prompts twice on a terminal, or reads one line from stdin when piped.
func readPassword(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("no password on stdin")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprint(os.Stderr, prompt)
	a, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "Repeat: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(a) != string(b) {
		return "", errors.New("passwords don't match")
	}
	return string(a), nil
}

func audit(ctx context.Context, q *gen.Queries, adminID *uuid.UUID, action string, meta map[string]any) {
	b, _ := json.Marshal(meta)
	_ = q.InsertAudit(ctx, gen.InsertAuditParams{AdminID: adminID, Action: action, TargetType: "admin", Metadata: b})
}

func adminByEmail(ctx context.Context, q *gen.Queries, email string) (gen.Admin, error) {
	a, err := q.GetAdminByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, pgx.ErrNoRows) {
		return a, fmt.Errorf("no admin with email %q", email)
	}
	return a, err
}

func adminCreateCmd() *cobra.Command {
	var email string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create the admin account (instead of the setup page)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withDB(func(ctx context.Context, _ *pgxpool.Pool, q *gen.Queries) error {
				if n, err := q.CountAdmins(ctx); err != nil {
					return err
				} else if n > 0 {
					return errors.New("an admin already exists; use reset-password instead")
				}
				pw, err := readPassword("Password: ")
				if err != nil {
					return err
				}
				if err := auth.ValidatePassword(pw); err != nil {
					return err
				}
				h, err := auth.HashPassword(pw)
				if err != nil {
					return err
				}
				a, err := q.CreateAdmin(ctx, gen.CreateAdminParams{ID: uuid.Must(uuid.NewV7()), Email: strings.TrimSpace(email), PasswordHash: h})
				if err != nil {
					return err
				}
				audit(ctx, q, &a.ID, "admin.create_cli", map[string]any{"email": a.Email})
				fmt.Printf("Created admin %s\n", a.Email)
				return nil
			})
		},
	}
	cmd.Flags().StringVar(&email, "email", "", "admin email")
	_ = cmd.MarkFlagRequired("email")
	return cmd
}

func resetPasswordCmd() *cobra.Command {
	var email string
	cmd := &cobra.Command{
		Use:   "reset-password",
		Short: "Set a new password and sign out every session",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withDB(func(ctx context.Context, _ *pgxpool.Pool, q *gen.Queries) error {
				a, err := adminByEmail(ctx, q, email)
				if err != nil {
					return err
				}
				pw, err := readPassword("New password: ")
				if err != nil {
					return err
				}
				if err := auth.ValidatePassword(pw); err != nil {
					return err
				}
				h, err := auth.HashPassword(pw)
				if err != nil {
					return err
				}
				if err := q.UpdateAdminPassword(ctx, gen.UpdateAdminPasswordParams{ID: a.ID, PasswordHash: h}); err != nil {
					return err
				}
				if a.LoginMode == "passkey_only" {
					_ = q.UpdateAdminLoginMode(ctx, gen.UpdateAdminLoginModeParams{ID: a.ID, LoginMode: "password_or_passkey"})
					fmt.Println("Sign-in method switched to \"password or passkey\" so the new password works.")
				}
				_ = q.DeleteAllSessions(ctx, a.ID)
				audit(ctx, q, &a.ID, "password.reset_cli", map[string]any{"email": a.Email})
				fmt.Printf("Password reset for %s. All sessions were signed out.\n", a.Email)
				return nil
			})
		},
	}
	cmd.Flags().StringVar(&email, "email", "", "admin email")
	_ = cmd.MarkFlagRequired("email")
	return cmd
}

func resetPasskeysCmd() *cobra.Command {
	var email string
	cmd := &cobra.Command{
		Use:   "reset-passkeys",
		Short: "Remove every passkey and allow password sign-in again",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withDB(func(ctx context.Context, _ *pgxpool.Pool, q *gen.Queries) error {
				a, err := adminByEmail(ctx, q, email)
				if err != nil {
					return err
				}
				n, err := q.DeleteAllPasskeys(ctx, a.ID)
				if err != nil {
					return err
				}
				_ = q.UpdateAdminLoginMode(ctx, gen.UpdateAdminLoginModeParams{ID: a.ID, LoginMode: "password_or_passkey"})
				_ = q.DeleteAllSessions(ctx, a.ID)
				audit(ctx, q, &a.ID, "passkeys.reset_cli", map[string]any{"email": a.Email, "removed": n})
				fmt.Printf("Removed %d passkey(s) for %s; password sign-in is on. All sessions were signed out.\n", n, a.Email)
				return nil
			})
		},
	}
	cmd.Flags().StringVar(&email, "email", "", "admin email")
	_ = cmd.MarkFlagRequired("email")
	return cmd
}

func rotateKeyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rotate-key",
		Short: "Re-encrypt all secrets with RAVEN_MASTER_KEY (old key in RAVEN_MASTER_KEY_OLD)",
		Long: `Generate a new key, set RAVEN_MASTER_KEY to it and RAVEN_MASTER_KEY_OLD to the previous one,
run this command, then remove RAVEN_MASTER_KEY_OLD. Raven can keep running during rotation.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			keys, err := crypto.New(cfg.MasterKey, cfg.MasterKeyOld)
			if err != nil {
				return err
			}
			return withDB(func(ctx context.Context, pool *pgxpool.Pool, q *gen.Queries) error {
				rows, err := q.ListSecretConnections(ctx)
				if err != nil {
					return err
				}
				rotated, skipped := 0, 0
				err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
					qt := q.WithTx(tx)
					for _, r := range rows {
						if !keys.NeedsRotation(r.SecretEnc) {
							skipped++
							continue
						}
						plain, err := keys.Decrypt(r.SecretEnc, r.ID[:])
						if err != nil {
							return fmt.Errorf("connection %s: %w (is RAVEN_MASTER_KEY_OLD set?)", r.ID, err)
						}
						enc, err := keys.Encrypt(plain, r.ID[:])
						if err != nil {
							return err
						}
						if err := qt.UpdateConnectionSecret(ctx, gen.UpdateConnectionSecretParams{ID: r.ID, SecretEnc: enc}); err != nil {
							return err
						}
						rotated++
					}
					return nil
				})
				if err != nil {
					return err
				}
				audit(ctx, q, nil, "master_key.rotate", map[string]any{"rotated": rotated})
				fmt.Printf("Re-encrypted %d secret(s); %d already used the current key.\n", rotated, skipped)
				if len(cfg.MasterKeyOld) > 0 {
					fmt.Println("You can now remove RAVEN_MASTER_KEY_OLD.")
				}
				return nil
			})
		},
	}
}
