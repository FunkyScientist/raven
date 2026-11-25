-- name: ListPasskeys :many
SELECT * FROM webauthn_credentials WHERE admin_id = $1 ORDER BY created_at;

-- name: GetPasskeyByCredentialID :one
SELECT * FROM webauthn_credentials WHERE credential_id = $1;

-- name: CreatePasskey :one
INSERT INTO webauthn_credentials (id, admin_id, credential_id, public_key, attestation_type, aaguid, sign_count, transports, backup_eligible, backup_state, name, data)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING *;

-- name: TouchPasskey :exec
UPDATE webauthn_credentials SET sign_count = $2, backup_state = $3, data = $4, last_used_at = now() WHERE id = $1;

-- name: RenamePasskey :execrows
UPDATE webauthn_credentials SET name = $3 WHERE id = $1 AND admin_id = $2;

-- name: DeletePasskey :execrows
DELETE FROM webauthn_credentials WHERE id = $1 AND admin_id = $2;

-- name: DeleteAllPasskeys :execrows
DELETE FROM webauthn_credentials WHERE admin_id = $1;

-- name: CountPasskeys :one
SELECT count(*) FROM webauthn_credentials WHERE admin_id = $1;

-- name: CreateChallenge :exec
INSERT INTO webauthn_challenges (id, admin_id, kind, session, expires_at) VALUES ($1, $2, $3, $4, now() + interval '5 minutes');

-- name: TakeChallenge :one
DELETE FROM webauthn_challenges WHERE id = $1 AND kind = $2 AND expires_at > now() RETURNING *;

-- name: ListAdmins :many
SELECT * FROM admins ORDER BY created_at;

-- name: ListSecretConnections :many
SELECT id, secret_enc FROM connections WHERE secret_enc IS NOT NULL;
