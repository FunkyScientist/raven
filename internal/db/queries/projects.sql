-- name: ListProjects :many
SELECT p.*,
  coalesce((SELECT max(created_at) FROM alerts a WHERE a.project_id = p.id), 'epoch'::timestamptz)::timestamptz AS last_alert_at,
  (SELECT count(*) FROM alerts a WHERE a.project_id = p.id AND a.created_at > now() - interval '24 hours') AS alerts_24h,
  (SELECT count(*) FROM destinations d WHERE d.project_id = p.id) AS destination_count
FROM projects p
ORDER BY p.is_system, p.name;

-- name: GetProject :one
SELECT * FROM projects WHERE id = $1;

-- name: GetProjectBySlug :one
SELECT * FROM projects WHERE slug = $1;

-- name: GetSystemProject :one
SELECT * FROM projects WHERE is_system LIMIT 1;

-- name: CreateProject :one
INSERT INTO projects (id, slug, name, description) VALUES ($1, $2, $3, $4) RETURNING *;

-- name: UpdateProject :one
UPDATE projects SET
  name = $2,
  description = $3,
  enabled = $4,
  queue_when_disconnected = $5,
  max_alert_age_seconds = $6,
  digest_on_reconnect = $7,
  digest_threshold = $8,
  dedupe_window_seconds = $9,
  rate_limit_per_minute = $10,
  default_format = $11,
  retention_days = $12,
  updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteProject :exec
DELETE FROM projects WHERE id = $1 AND NOT is_system;

-- name: ListAPIKeys :many
SELECT * FROM api_keys WHERE project_id = $1 ORDER BY revoked_at NULLS FIRST, created_at DESC;

-- name: CreateAPIKey :one
INSERT INTO api_keys (id, project_id, name, prefix, key_hash) VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: RevokeAPIKey :execrows
UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND project_id = $2 AND revoked_at IS NULL;

-- name: GetAPIKeyByHash :one
SELECT k.id, k.project_id, k.last_used_at, k.revoked_at
FROM api_keys k WHERE k.key_hash = $1;

-- name: TouchAPIKey :exec
UPDATE api_keys SET last_used_at = now() WHERE id = $1;
