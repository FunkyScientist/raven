-- name: InsertAlert :one
INSERT INTO alerts (id, project_id, api_key_id, level, subject, message, format, tags, metadata, dedupe_key, idempotency_key, expires_at, source_ip, is_system, is_test)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: GetAlert :one
SELECT * FROM alerts WHERE id = $1;

-- name: GetAlertByIdempotency :one
SELECT * FROM alerts WHERE project_id = $1 AND idempotency_key = $2;

-- name: InsertAttachment :exec
INSERT INTO alert_attachments (id, alert_id, filename, content_type, size_bytes, sha256, storage_path)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListAttachments :many
SELECT * FROM alert_attachments WHERE alert_id = $1 ORDER BY filename;

-- name: GetAttachment :one
SELECT * FROM alert_attachments WHERE id = $1;

-- name: InsertDelivery :one
INSERT INTO deliveries (id, alert_id, destination_id, connection_id, status, held_since, digest_body)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING *;

-- name: GetDelivery :one
SELECT * FROM deliveries WHERE id = $1;

-- name: GetDeliveryForUpdate :one
SELECT * FROM deliveries WHERE id = $1 FOR UPDATE;

-- name: ListAlertDeliveries :many
SELECT dl.*, coalesce(d.slug, '')::text AS destination_slug, coalesce(d.name, '')::text AS destination_name,
  c.kind AS connection_kind, c.name AS connection_name
FROM deliveries dl
LEFT JOIN destinations d ON d.id = dl.destination_id
JOIN connections c ON c.id = dl.connection_id
WHERE dl.alert_id = $1
ORDER BY dl.created_at;

-- name: MarkSending :exec
UPDATE deliveries SET status = 'sending', attempts = attempts + 1, updated_at = now() WHERE id = $1;

-- name: MarkSent :exec
UPDATE deliveries SET status = 'sent', provider_message_id = $2, sent_at = now(), last_error = '', held_since = NULL, updated_at = now() WHERE id = $1;

-- name: SetDeliveryStatus :one
UPDATE deliveries SET status = $2, last_error = $3,
  held_since = CASE WHEN $2 = 'held' THEN coalesce(held_since, now()) ELSE held_since END,
  updated_at = now()
WHERE id = $1 RETURNING *;

-- name: ListHeldForConnection :many
SELECT dl.*, a.expires_at AS alert_expires_at, a.level AS alert_level, a.subject AS alert_subject,
  a.message AS alert_message, a.created_at AS alert_created_at, a.project_id
FROM deliveries dl JOIN alerts a ON a.id = dl.alert_id
WHERE dl.connection_id = $1 AND dl.status = 'held'
ORDER BY dl.created_at
FOR UPDATE OF dl SKIP LOCKED;

-- name: ListHeldDeliveries :many
SELECT dl.*, a.level AS alert_level, a.subject AS alert_subject, a.message AS alert_message, p.slug AS project_slug,
  coalesce(d.name, '')::text AS destination_name
FROM deliveries dl JOIN alerts a ON a.id = dl.alert_id JOIN projects p ON p.id = a.project_id
LEFT JOIN destinations d ON d.id = dl.destination_id
WHERE dl.connection_id = $1 AND dl.status = 'held'
ORDER BY dl.created_at DESC
LIMIT 200;

-- name: SuppressIntoDigest :exec
UPDATE deliveries SET status = 'suppressed', digest_id = sqlc.arg(digest_id)::uuid, updated_at = now() WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ExpireDeliveries :many
UPDATE deliveries dl SET status = 'expired', last_error = 'alert expired before it could be sent', updated_at = now()
FROM alerts a
WHERE a.id = dl.alert_id AND dl.status IN ('held', 'pending') AND a.expires_at IS NOT NULL AND a.expires_at < now()
RETURNING dl.id, dl.alert_id, dl.status;

-- name: ListAlerts :many
SELECT a.id, a.project_id, a.level, a.subject, a.message, a.tags, a.created_at, a.is_system, a.is_test,
  p.slug AS project_slug, p.name AS project_name,
  (SELECT count(*) FROM deliveries dl WHERE dl.alert_id = a.id) AS delivery_count,
  (SELECT count(*) FROM deliveries dl WHERE dl.alert_id = a.id AND dl.status = 'sent') AS sent_count,
  (SELECT count(*) FROM deliveries dl WHERE dl.alert_id = a.id AND dl.status IN ('failed', 'expired')) AS failed_count,
  (SELECT count(*) FROM deliveries dl WHERE dl.alert_id = a.id AND dl.status IN ('pending', 'sending', 'held')) AS pending_count,
  coalesce((SELECT count FROM dedupe_state ds WHERE ds.alert_id = a.id LIMIT 1), 1)::int AS repeat_count
FROM alerts a JOIN projects p ON p.id = a.project_id
WHERE (sqlc.narg('project')::uuid IS NULL OR a.project_id = sqlc.narg('project'))
  AND (sqlc.narg('level')::alert_level IS NULL OR a.level = sqlc.narg('level'))
  AND (sqlc.narg('q')::text IS NULL OR a.subject ILIKE '%' || sqlc.narg('q') || '%' OR a.message ILIKE '%' || sqlc.narg('q') || '%' OR a.id::text LIKE lower(sqlc.narg('q')) || '%' OR (length(sqlc.narg('q')) >= 6 AND a.id::text LIKE '%' || lower(sqlc.narg('q'))))
  AND (sqlc.narg('status')::delivery_status IS NULL OR EXISTS (SELECT 1 FROM deliveries dl WHERE dl.alert_id = a.id AND dl.status = sqlc.narg('status')))
  AND (sqlc.narg('before_at')::timestamptz IS NULL OR (a.created_at, a.id) < (sqlc.narg('before_at'), sqlc.narg('before_id')::uuid))
ORDER BY a.created_at DESC, a.id DESC
LIMIT $1;

-- name: GetDedupe :one
SELECT * FROM dedupe_state WHERE project_id = $1 AND dedupe_key = $2 FOR UPDATE;

-- name: UpsertDedupe :exec
INSERT INTO dedupe_state (project_id, dedupe_key, alert_id, first_seen, last_seen, count)
VALUES ($1, $2, $3, now(), now(), 1)
ON CONFLICT (project_id, dedupe_key) DO UPDATE SET alert_id = $3, first_seen = now(), last_seen = now(), count = 1;

-- name: BumpDedupe :one
UPDATE dedupe_state SET last_seen = now(), count = count + 1 WHERE project_id = $1 AND dedupe_key = $2 RETURNING count;

-- name: GetSetting :one
SELECT value FROM system_settings WHERE key = $1;

-- name: SetSetting :exec
INSERT INTO system_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = $2;

-- name: SystemAlertExists :one
SELECT EXISTS (SELECT 1 FROM alerts WHERE is_system AND dedupe_key = $1);

-- name: CountHeld :one
SELECT count(*) FROM deliveries WHERE connection_id = $1 AND status = 'held';

-- name: DeleteOldAlerts :execrows
DELETE FROM alerts a USING projects p
WHERE a.project_id = p.id AND a.created_at < now() - make_interval(days => p.retention_days);

-- name: ListPurgeableAttachments :many
SELECT at.id, at.storage_path FROM alert_attachments at JOIN alerts a ON a.id = at.alert_id
WHERE at.purged_at IS NULL AND a.created_at < now() - make_interval(days => sqlc.arg(days)::int)
LIMIT 1000;

-- name: MarkAttachmentPurged :exec
UPDATE alert_attachments SET purged_at = now() WHERE id = $1;

-- name: StoragePathInUse :one
SELECT EXISTS (SELECT 1 FROM alert_attachments WHERE storage_path = $1 AND purged_at IS NULL);

-- name: ListAllStoragePaths :many
SELECT DISTINCT storage_path FROM alert_attachments;
