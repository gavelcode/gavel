-- +goose Up

CREATE TABLE gavelspace_version_marks (
    tenant_id UUID NOT NULL,
    name      TEXT NOT NULL,
    version   BIGINT NOT NULL,
    PRIMARY KEY (tenant_id, name)
);

INSERT INTO gavelspace_version_marks (tenant_id, name, version)
SELECT tenant_id, name, version FROM gavelspaces;

DELETE FROM gavelspace_projects AS stored
USING (
    SELECT DISTINCT ON (member.tenant_id, member.project_id)
           member.tenant_id,
           member.project_id,
           member.gavelspace_name AS keeper
    FROM gavelspace_projects AS member
    JOIN gavelspaces AS owner
      ON owner.tenant_id = member.tenant_id AND owner.name = member.gavelspace_name
    ORDER BY member.tenant_id, member.project_id, owner.created_at, owner.name
) AS kept
WHERE stored.tenant_id = kept.tenant_id
  AND stored.project_id = kept.project_id
  AND stored.gavelspace_name <> kept.keeper;

CREATE UNIQUE INDEX gavelspace_projects_project_key ON gavelspace_projects (tenant_id, project_id);
