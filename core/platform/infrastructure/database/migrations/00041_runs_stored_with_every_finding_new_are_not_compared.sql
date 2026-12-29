-- +goose Up

CREATE TEMPORARY TABLE runs_stored_without_comparison ON COMMIT DROP AS
SELECT c.id FROM casefiles AS c
WHERE c.compared
  AND c.new_findings < c.total_findings
  AND NOT EXISTS (SELECT 1 FROM findings AS other WHERE other.casefile_id = c.id AND other.status <> 'new');

UPDATE findings SET status = 'not_compared'
WHERE casefile_id IN (SELECT id FROM runs_stored_without_comparison);

UPDATE casefiles
SET compared = false, new_findings = 0, existing_findings = 0, resolved_findings = 0
WHERE id IN (SELECT id FROM runs_stored_without_comparison);
