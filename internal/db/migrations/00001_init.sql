-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA public;

CREATE TYPE alert_level       AS ENUM ('info', 'warning', 'critical');
CREATE TYPE connection_kind   AS ENUM ('smtp', 'graph', 'discord', 'whatsapp');
CREATE TYPE connection_status AS ENUM ('unknown', 'pending_link', 'healthy', 'degraded', 'disconnected', 'needs_action', 'disabled');
CREATE TYPE delivery_status   AS ENUM ('pending', 'sending', 'held', 'sent', 'failed', 'expired', 'suppressed', 'cancelled');
CREATE TYPE message_format    AS ENUM ('text', 'markdown', 'html');

-- admin & auth ---------------------------------------------------------------

CREATE TABLE admins (
  id             uuid PRIMARY KEY,
  email          citext UNIQUE NOT NULL,
  password_hash  text NOT NULL,
  login_mode     text NOT NULL DEFAULT 'password_or_passkey',
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE webauthn_credentials (
  id               uuid PRIMARY KEY,
  admin_id         uuid NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
  credential_id    bytea UNIQUE NOT NULL,
  public_key       bytea NOT NULL,
  attestation_type text NOT NULL,
  aaguid           bytea,
  sign_count       bigint NOT NULL DEFAULT 0,
  transports       text[] NOT NULL DEFAULT '{}',
  backup_eligible  boolean NOT NULL DEFAULT false,
  backup_state     boolean NOT NULL DEFAULT false,
  name             text NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  last_used_at     timestamptz
);

CREATE TABLE sessions (
  id             uuid PRIMARY KEY,
  token_hash     bytea UNIQUE NOT NULL,
  admin_id       uuid NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
  stage          text NOT NULL DEFAULT 'full',
  created_at     timestamptz NOT NULL DEFAULT now(),
  last_seen_at   timestamptz NOT NULL DEFAULT now(),
  expires_at     timestamptz NOT NULL,
  ip             inet,
  user_agent     text NOT NULL DEFAULT ''
);
CREATE INDEX ON sessions (admin_id);

CREATE TABLE webauthn_challenges (
  id          uuid PRIMARY KEY,
  admin_id    uuid REFERENCES admins(id) ON DELETE CASCADE,
  kind        text NOT NULL,
  session     jsonb NOT NULL,
  expires_at  timestamptz NOT NULL
);

CREATE TABLE login_attempts (
  id       bigserial PRIMARY KEY,
  ip       inet NOT NULL,
  email    citext,
  success  boolean NOT NULL,
  at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON login_attempts (ip, at DESC);
CREATE INDEX ON login_attempts (email, at DESC);

CREATE TABLE audit_log (
  id           bigserial PRIMARY KEY,
  admin_id     uuid REFERENCES admins(id) ON DELETE SET NULL,
  action       text NOT NULL,
  target_type  text NOT NULL DEFAULT '',
  target_id    text NOT NULL DEFAULT '',
  metadata     jsonb NOT NULL DEFAULT '{}',
  ip           inet,
  at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON audit_log (at DESC);

-- projects -------------------------------------------------------------------

CREATE TABLE projects (
  id                       uuid PRIMARY KEY,
  slug                     text UNIQUE NOT NULL,
  name                     text NOT NULL,
  description              text NOT NULL DEFAULT '',
  enabled                  boolean NOT NULL DEFAULT true,
  is_system                boolean NOT NULL DEFAULT false,
  queue_when_disconnected  boolean NOT NULL DEFAULT true,
  max_alert_age_seconds    int DEFAULT 86400,
  digest_on_reconnect      boolean NOT NULL DEFAULT true,
  digest_threshold         int NOT NULL DEFAULT 5,
  dedupe_window_seconds    int NOT NULL DEFAULT 600,
  rate_limit_per_minute    int NOT NULL DEFAULT 60,
  default_format           message_format NOT NULL DEFAULT 'text',
  retention_days           int NOT NULL DEFAULT 30,
  created_at               timestamptz NOT NULL DEFAULT now(),
  updated_at               timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE api_keys (
  id            uuid PRIMARY KEY,
  project_id    uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  name          text NOT NULL,
  prefix        text NOT NULL,
  key_hash      bytea UNIQUE NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  last_used_at  timestamptz,
  revoked_at    timestamptz
);
CREATE INDEX ON api_keys (project_id);

-- connections & destinations -------------------------------------------------

CREATE TABLE connections (
  id                    uuid PRIMARY KEY,
  kind                  connection_kind NOT NULL,
  name                  text NOT NULL,
  config                jsonb NOT NULL DEFAULT '{}',
  secret_enc            bytea,
  secret_set_at         timestamptz,
  enabled               boolean NOT NULL DEFAULT true,
  status                connection_status NOT NULL DEFAULT 'unknown',
  status_reason         text NOT NULL DEFAULT '',
  status_changed_at     timestamptz NOT NULL DEFAULT now(),
  last_check_at         timestamptz,
  last_healthy_at       timestamptz,
  consecutive_failures  int NOT NULL DEFAULT 0,
  health_interval_seconds int,
  notify_on_status      boolean NOT NULL DEFAULT true,
  credential_expires_at timestamptz,
  wa_jid                text,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE connection_events (
  id             bigserial PRIMARY KEY,
  connection_id  uuid NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
  status         connection_status NOT NULL,
  reason         text NOT NULL DEFAULT '',
  at             timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON connection_events (connection_id, at DESC);

CREATE TABLE destinations (
  id             uuid PRIMARY KEY,
  project_id     uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  connection_id  uuid NOT NULL REFERENCES connections(id) ON DELETE RESTRICT,
  slug           text NOT NULL,
  name           text NOT NULL,
  target         jsonb NOT NULL DEFAULT '{}',
  is_default     boolean NOT NULL DEFAULT false,
  min_level      alert_level NOT NULL DEFAULT 'info',
  enabled        boolean NOT NULL DEFAULT true,
  created_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (project_id, slug)
);

CREATE TABLE routing_rules (
  id           uuid PRIMARY KEY,
  project_id   uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  name         text NOT NULL,
  priority     int NOT NULL DEFAULT 100,
  match_levels alert_level[] NOT NULL DEFAULT '{}',
  match_tags   text[] NOT NULL DEFAULT '{}',
  stop         boolean NOT NULL DEFAULT false,
  enabled      boolean NOT NULL DEFAULT true,
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE routing_rule_destinations (
  rule_id        uuid REFERENCES routing_rules(id) ON DELETE CASCADE,
  destination_id uuid REFERENCES destinations(id) ON DELETE CASCADE,
  PRIMARY KEY (rule_id, destination_id)
);

-- alerts & deliveries --------------------------------------------------------

CREATE TABLE alerts (
  id               uuid PRIMARY KEY,
  project_id       uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  api_key_id       uuid REFERENCES api_keys(id) ON DELETE SET NULL,
  level            alert_level NOT NULL DEFAULT 'info',
  subject          text NOT NULL DEFAULT '',
  message          text NOT NULL,
  format           message_format NOT NULL,
  tags             text[] NOT NULL DEFAULT '{}',
  metadata         jsonb NOT NULL DEFAULT '{}',
  dedupe_key       text,
  idempotency_key  text,
  expires_at       timestamptz,
  source_ip        inet,
  is_system        boolean NOT NULL DEFAULT false,
  is_test          boolean NOT NULL DEFAULT false,
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (project_id, idempotency_key)
);
CREATE INDEX ON alerts (project_id, created_at DESC);
CREATE INDEX ON alerts (created_at DESC, id DESC);

CREATE TABLE alert_attachments (
  id            uuid PRIMARY KEY,
  alert_id      uuid NOT NULL REFERENCES alerts(id) ON DELETE CASCADE,
  filename      text NOT NULL,
  content_type  text NOT NULL,
  size_bytes    bigint NOT NULL,
  sha256        bytea NOT NULL,
  storage_path  text NOT NULL,
  purged_at     timestamptz
);
CREATE INDEX ON alert_attachments (alert_id);

CREATE TABLE deliveries (
  id                   uuid PRIMARY KEY,
  alert_id             uuid NOT NULL REFERENCES alerts(id) ON DELETE CASCADE,
  destination_id       uuid REFERENCES destinations(id) ON DELETE SET NULL,
  connection_id        uuid NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
  status               delivery_status NOT NULL DEFAULT 'pending',
  attempts             int NOT NULL DEFAULT 0,
  last_error           text NOT NULL DEFAULT '',
  provider_message_id  text,
  digest_id            uuid REFERENCES deliveries(id) ON DELETE SET NULL,
  digest_body          text,
  held_since           timestamptz,
  sent_at              timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON deliveries (connection_id, status) WHERE status IN ('held', 'pending');
CREATE INDEX ON deliveries (alert_id);
CREATE INDEX ON deliveries (created_at DESC);

CREATE TABLE dedupe_state (
  project_id   uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  dedupe_key   text NOT NULL,
  alert_id     uuid NOT NULL REFERENCES alerts(id) ON DELETE CASCADE,
  first_seen   timestamptz NOT NULL,
  last_seen    timestamptz NOT NULL,
  count        int NOT NULL DEFAULT 1,
  PRIMARY KEY (project_id, dedupe_key)
);

CREATE TABLE system_settings (
  key    text PRIMARY KEY,
  value  jsonb NOT NULL
);

INSERT INTO projects (id, slug, name, description, is_system, digest_on_reconnect, dedupe_window_seconds)
VALUES (gen_random_uuid(), 'raven-system', 'Raven System', 'Alerts about Raven itself', true, false, 3600);

INSERT INTO system_settings (key, value) VALUES
  ('system_destinations', '[]'),
  ('attachment_retention_days', '7'),
  ('heartbeat_url', '""');

-- +goose Down
DROP SCHEMA raven CASCADE;
