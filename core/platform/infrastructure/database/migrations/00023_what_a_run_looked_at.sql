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
