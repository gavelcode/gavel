-- +goose Up

ALTER TABLE projects DROP CONSTRAINT projects_key_key;
ALTER TABLE projects ADD CONSTRAINT projects_tenant_key_key UNIQUE (tenant_id, key);

ALTER TABLE gavelspace_projects ADD COLUMN tenant_id UUID;
UPDATE gavelspace_projects gp
    SET tenant_id = (SELECT g.tenant_id FROM gavelspaces g WHERE g.name = gp.gavelspace_name)
    WHERE tenant_id IS NULL;

ALTER TABLE gavelspace_projects DROP CONSTRAINT gavelspace_projects_gavelspace_name_fkey;
ALTER TABLE gavelspaces DROP CONSTRAINT gavelspaces_pkey;
ALTER TABLE gavelspaces ADD CONSTRAINT gavelspaces_pkey PRIMARY KEY (tenant_id, name);

ALTER TABLE gavelspace_projects ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE gavelspace_projects DROP CONSTRAINT gavelspace_projects_pkey;
ALTER TABLE gavelspace_projects ADD CONSTRAINT gavelspace_projects_pkey
    PRIMARY KEY (tenant_id, gavelspace_name, project_id);
ALTER TABLE gavelspace_projects ADD CONSTRAINT gavelspace_projects_gavelspace_fkey
    FOREIGN KEY (tenant_id, gavelspace_name) REFERENCES gavelspaces(tenant_id, name) ON DELETE CASCADE;
