-- name: CountAdmins :one
SELECT count(*) FROM admins;

-- name: CreateAdmin :one
INSERT INTO admins (id, email, password_hash) VALUES ($1, $2, $3) RETURNING *;

-- name: GetAdminByEmail :one
SELECT * FROM admins WHERE email = $1;

-- name: GetAdmin :one
SELECT * FROM admins WHERE id = $1;

-- name: UpdateAdminPassword :exec
UPDATE admins SET password_hash = $2, updated_at = now() WHERE id = $1;

-- name: UpdateAdminLoginMode :exec
UPDATE admins SET login_mode = $2, updated_at = now() WHERE id = $1;

-- name: CreateSession :one
INSERT INTO sessions (id, token_hash, admin_id, stage, expires_at, ip, user_agent)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING *;

-- name: GetSessionByHash :one
SELECT * FROM sessions WHERE token_hash = $1 AND expires_at > now();

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now() WHERE id = $1;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = $1;

-- name: DeleteAdminSession :execrows
DELETE FROM sessions WHERE id = $1 AND admin_id = $2;

-- name: DeleteOtherSessions :execrows
DELETE FROM sessions WHERE admin_id = $1 AND id <> $2;

-- name: DeleteAllSessions :exec
DELETE FROM sessions WHERE admin_id = $1;

-- name: ListSessions :many
SELECT * FROM sessions WHERE admin_id = $1 AND expires_at > now() ORDER BY last_seen_at DESC;

-- name: RecordLoginAttempt :exec
INSERT INTO login_attempts (ip, email, success) VALUES ($1, $2, $3);

-- name: CountFailedByIP :one
SELECT count(*) FROM login_attempts WHERE ip = $1 AND NOT success AND at > now() - interval '15 minutes';

-- name: RecentAttemptsByEmail :many
SELECT success, at FROM login_attempts WHERE email = $1 ORDER BY at DESC LIMIT 12;

-- name: InsertAudit :exec
INSERT INTO audit_log (admin_id, action, target_type, target_id, metadata, ip)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListAudit :many
SELECT a.*, coalesce(ad.email, '')::text AS admin_email
FROM audit_log a LEFT JOIN admins ad ON ad.id = a.admin_id
WHERE (sqlc.narg('before')::bigint IS NULL OR a.id < sqlc.narg('before'))
  AND (sqlc.narg('action')::text IS NULL OR a.action LIKE sqlc.narg('action') || '%')
ORDER BY a.id DESC
LIMIT $1;
