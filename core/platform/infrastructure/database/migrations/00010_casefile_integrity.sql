-- +goose Up

ALTER TABLE casefiles ADD COLUMN version INTEGER NOT NULL DEFAULT 1;

CREATE TABLE license_dependencies (
    id          INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    evidence_id UUID NOT NULL REFERENCES evidences(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    version     TEXT NOT NULL,
    license     TEXT NOT NULL
);

CREATE INDEX idx_license_dependencies_evidence ON license_dependencies(evidence_id);

ALTER TABLE tool_execution_failures ADD COLUMN degraded BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE tool_execution_failures ADD COLUMN provenance TEXT NOT NULL DEFAULT 'catalog';

ALTER TABLE findings ADD COLUMN provenance TEXT NOT NULL DEFAULT 'catalog';
