-- +goose Up

ALTER TABLE pleadings ALTER COLUMN tenant_id SET NOT NULL;
