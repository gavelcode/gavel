-- +goose Up

ALTER TABLE gavelspaces ALTER COLUMN tenant_id SET NOT NULL;
