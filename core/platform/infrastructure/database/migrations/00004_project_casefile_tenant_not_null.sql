-- +goose Up

ALTER TABLE projects ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE casefiles ALTER COLUMN tenant_id SET NOT NULL;
