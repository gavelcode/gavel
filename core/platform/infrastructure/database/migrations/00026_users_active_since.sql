-- +goose Up

ALTER TABLE iam_users ADD COLUMN active_since TIMESTAMPTZ;

UPDATE iam_users SET active_since = created_at;

ALTER TABLE iam_users ALTER COLUMN active_since SET NOT NULL;
