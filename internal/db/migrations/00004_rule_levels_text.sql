-- pgx can't send arrays of a custom enum without registering the type on every
-- connection, so store rule levels as text with a check instead.

-- +goose Up
ALTER TABLE routing_rules ALTER COLUMN match_levels DROP DEFAULT;
ALTER TABLE routing_rules ALTER COLUMN match_levels TYPE text[] USING match_levels::text[];
ALTER TABLE routing_rules ALTER COLUMN match_levels SET DEFAULT '{}';
ALTER TABLE routing_rules ADD CONSTRAINT routing_rules_match_levels_check
  CHECK (match_levels <@ ARRAY['info', 'warning', 'critical']::text[]);

-- +goose Down
ALTER TABLE routing_rules DROP CONSTRAINT routing_rules_match_levels_check;
ALTER TABLE routing_rules ALTER COLUMN match_levels DROP DEFAULT;
ALTER TABLE routing_rules ALTER COLUMN match_levels TYPE alert_level[] USING match_levels::alert_level[];
ALTER TABLE routing_rules ALTER COLUMN match_levels SET DEFAULT '{}';
