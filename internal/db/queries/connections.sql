-- name: ListConnections :many
SELECT c.*,
  (SELECT count(*) FROM destinations d WHERE d.connection_id = c.id) AS destination_count,
  (SELECT count(*) FROM deliveries dl WHERE dl.connection_id = c.id AND dl.status = 'held') AS held_count
FROM connections c
ORDER BY c.kind, c.name;

-- name: GetConnection :one
SELECT * FROM connections WHERE id = $1;

-- name: CreateConnection :one
INSERT INTO connections (id, kind, name, config, secret_enc, secret_set_at, status, credential_expires_at, health_interval_seconds, notify_on_status)
VALUES ($1, $2, $3, $4, $5, CASE WHEN $5::bytea IS NULL THEN NULL ELSE now() END, $6, $7, $8, $9)
RETURNING *;

-- name: UpdateConnection :one
UPDATE connections SET
  name = $2, config = $3, enabled = $4, credential_expires_at = $5,
  health_interval_seconds = $6, notify_on_status = $7, updated_at = now()
WHERE id = $1 RETURNING *;

-- name: UpdateConnectionSecret :exec
UPDATE connections SET secret_enc = $2, secret_set_at = now(), updated_at = now() WHERE id = $1;

-- name: DeleteConnection :exec
DELETE FROM connections WHERE id = $1;

-- name: SetConnectionStatus :one
UPDATE connections SET
  status = $2,
  status_reason = $3,
  status_changed_at = CASE WHEN status <> $2 THEN now() ELSE status_changed_at END,
  last_check_at = now(),
  last_healthy_at = CASE WHEN $2 = 'healthy' THEN now() ELSE last_healthy_at END,
  consecutive_failures = $4
WHERE id = $1
RETURNING *;

-- name: InsertConnectionEvent :exec
INSERT INTO connection_events (connection_id, status, reason) VALUES ($1, $2, $3);

-- name: ListConnectionEvents :many
SELECT * FROM connection_events WHERE connection_id = $1 ORDER BY at DESC LIMIT $2;

-- name: SetConnectionJID :exec
UPDATE connections SET wa_jid = $2, updated_at = now() WHERE id = $1;

-- name: ListConnectionsByKind :many
SELECT * FROM connections WHERE kind = $1 ORDER BY created_at;

-- name: ListEnabledConnections :many
SELECT * FROM connections WHERE enabled ORDER BY created_at;

-- name: SetDownNotified :exec
UPDATE connections SET down_notified_at = $2 WHERE id = $1;

-- name: ListExpiringCredentials :many
SELECT * FROM connections
WHERE enabled AND credential_expires_at IS NOT NULL AND credential_expires_at < now() + interval '15 days';
