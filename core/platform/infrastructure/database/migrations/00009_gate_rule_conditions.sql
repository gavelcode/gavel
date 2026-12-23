-- +goose Up

ALTER TABLE project_quality_gate_rules ADD COLUMN min_resolved INTEGER;
ALTER TABLE project_quality_gate_rules ADD COLUMN min_delta DOUBLE PRECISION;
