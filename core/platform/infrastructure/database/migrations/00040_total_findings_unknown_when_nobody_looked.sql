-- +goose Up
ALTER TABLE casefiles ALTER COLUMN total_findings DROP NOT NULL;
ALTER TABLE casefiles ALTER COLUMN total_findings DROP DEFAULT;

UPDATE casefiles AS c
SET total_findings = NULL
WHERE c.verdict_outcome IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM evidences AS e
      WHERE e.casefile_id = c.id
        AND e.subtype IN ('code_quality', 'complexity', 'sast', 'secrets', 'malware', 'dast', 'sca')
  );
