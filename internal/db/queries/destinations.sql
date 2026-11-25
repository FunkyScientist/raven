-- name: ListDestinations :many
SELECT d.*, c.kind AS connection_kind, c.name AS connection_name, c.status AS connection_status, c.enabled AS connection_enabled
FROM destinations d JOIN connections c ON c.id = d.connection_id
WHERE d.project_id = $1
ORDER BY d.is_default DESC, d.name;

-- name: ListDestinationsByConnection :many
SELECT d.*, p.slug AS project_slug, p.name AS project_name
FROM destinations d JOIN projects p ON p.id = d.project_id
WHERE d.connection_id = $1
ORDER BY p.name, d.name;

-- name: GetDestination :one
SELECT * FROM destinations WHERE id = $1;

-- name: CreateDestination :one
INSERT INTO destinations (id, project_id, connection_id, slug, name, target, is_default, min_level, enabled)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING *;

-- name: UpdateDestination :one
UPDATE destinations SET name = $3, target = $4, is_default = $5, min_level = $6, enabled = $7, slug = $8
WHERE id = $1 AND project_id = $2 RETURNING *;

-- name: DeleteDestination :execrows
DELETE FROM destinations WHERE id = $1 AND project_id = $2;

-- name: ListRules :many
SELECT r.*, coalesce(array_agg(rd.destination_id) FILTER (WHERE rd.destination_id IS NOT NULL), '{}')::uuid[] AS destination_ids
FROM routing_rules r LEFT JOIN routing_rule_destinations rd ON rd.rule_id = r.id
WHERE r.project_id = $1
GROUP BY r.id
ORDER BY r.priority, r.created_at;

-- name: CreateRule :one
INSERT INTO routing_rules (id, project_id, name, priority, match_levels, match_tags, stop, enabled)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: UpdateRule :one
UPDATE routing_rules SET name = $3, priority = $4, match_levels = $5, match_tags = $6, stop = $7, enabled = $8
WHERE id = $1 AND project_id = $2 RETURNING *;

-- name: DeleteRule :execrows
DELETE FROM routing_rules WHERE id = $1 AND project_id = $2;

-- name: ClearRuleDestinations :exec
DELETE FROM routing_rule_destinations WHERE rule_id = $1;

-- name: AddRuleDestination :exec
INSERT INTO routing_rule_destinations (rule_id, destination_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: SetRulePriority :exec
UPDATE routing_rules SET priority = $3 WHERE id = $1 AND project_id = $2;

-- name: ListEnabledDestinationIDs :many
SELECT d.id FROM destinations d JOIN connections c ON c.id = d.connection_id
WHERE d.project_id = $1 AND d.enabled AND c.enabled;
