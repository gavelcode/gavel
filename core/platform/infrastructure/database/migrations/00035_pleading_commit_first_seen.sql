-- +goose Up
ALTER TABLE pleadings ADD COLUMN run_commit_seen_at TIMESTAMPTZ;

UPDATE pleadings AS p
SET run_commit_seen_at = seen.first_seen
FROM (
    SELECT p2.id, min(c.commit_seen_at::timestamptz) AS first_seen
    FROM pleadings AS p2
    JOIN casefiles AS c
      ON c.tenant_id = p2.tenant_id AND c.project_id = p2.project_id
     AND c.commit_sha = p2.commit_sha AND c.branch = p2.run_branch
    GROUP BY p2.id
) AS seen
WHERE seen.id = p.id;

UPDATE pleadings SET run_commit_seen_at = run_started_at WHERE run_commit_seen_at IS NULL;

ALTER TABLE pleadings ALTER COLUMN run_commit_seen_at SET NOT NULL;
