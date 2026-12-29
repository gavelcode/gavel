-- +goose Up

UPDATE findings SET status = 'not_compared'
WHERE status = 'new'
  AND casefile_id IN (
      SELECT c.id FROM casefiles AS c
      WHERE c.compared
        AND c.new_findings < c.total_findings
        AND NOT EXISTS (SELECT 1 FROM findings AS other WHERE other.casefile_id = c.id AND other.status <> 'new')
  );
