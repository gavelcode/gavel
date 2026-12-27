-- +goose Up

ALTER TABLE iam_tenants ADD COLUMN active_since TIMESTAMPTZ;

UPDATE iam_tenants SET active_since = created_at;

ALTER TABLE iam_tenants ALTER COLUMN active_since SET DEFAULT now();

ALTER TABLE iam_tenants ALTER COLUMN active_since SET NOT NULL;

ALTER TABLE iam_users ADD COLUMN pending BOOLEAN NOT NULL DEFAULT false;

UPDATE iam_users
SET pending = true, is_active = false
WHERE NOT EXISTS (SELECT 1 FROM authentication_password_credentials AS c WHERE c.user_id = iam_users.id);
