-- +goose Up
ALTER TABLE project_baselines ADD COLUMN coverage_scope JSONB;
