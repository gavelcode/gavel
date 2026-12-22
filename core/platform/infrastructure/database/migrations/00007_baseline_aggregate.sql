-- +goose Up

ALTER TABLE project_baselines ADD COLUMN tenant_id UUID;
UPDATE project_baselines pb
    SET tenant_id = (SELECT p.tenant_id FROM projects p WHERE p.id = pb.project_id)
    WHERE tenant_id IS NULL;

ALTER TABLE project_baselines ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE project_baselines
    ADD CONSTRAINT project_baselines_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES iam_tenants(id) ON DELETE CASCADE;

ALTER TABLE project_baselines ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
