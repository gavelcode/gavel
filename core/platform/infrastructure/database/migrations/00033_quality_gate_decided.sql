-- +goose Up

ALTER TABLE projects ADD COLUMN quality_gate_decided BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE projects
SET quality_gate_decided = TRUE
WHERE EXISTS (SELECT 1 FROM project_quality_gate_rules WHERE project_quality_gate_rules.project_id = projects.id);

UPDATE project_quality_gate_rules
SET strategy_params = ('{"maxError":0,"maxWarning":0,"maxNote":0}'::jsonb || strategy_params::jsonb)::text
WHERE strategy_type = 'count_by_severity' AND strategy_params <> '';
