-- +goose Up
ALTER TABLE webauthn_credentials ADD COLUMN data jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE webauthn_credentials DROP COLUMN data;
