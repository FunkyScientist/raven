-- +goose Up
ALTER TABLE connections ADD COLUMN down_notified_at timestamptz;

-- +goose Down
ALTER TABLE connections DROP COLUMN down_notified_at;
