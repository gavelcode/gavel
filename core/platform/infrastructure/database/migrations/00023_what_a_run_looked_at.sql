-- +goose Up

ALTER TABLE rulings ADD COLUMN state TEXT NOT NULL DEFAULT 'passed';

UPDATE rulings
SET state = CASE
    WHEN passed = 0 THEN 'failed'
    WHEN subtype = 'tool_execution' AND detail LIKE 'incomplete analysis%' THEN 'incomplete'
    ELSE 'passed'
END;

ALTER TABLE casefiles ADD COLUMN scope_pattern TEXT;
ALTER TABLE casefiles ADD COLUMN scope_excludes JSONB;

ALTER TABLE project_baselines ADD COLUMN finding_origins JSONB NOT NULL DEFAULT '{}';
ALTER TABLE project_baselines ADD COLUMN violation_origins JSONB NOT NULL DEFAULT '{}';

ALTER TABLE casefiles ADD COLUMN baseline_takes_what_was_seen BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE casefiles ADD COLUMN baseline_takes_coverage BOOLEAN NOT NULL DEFAULT true;
