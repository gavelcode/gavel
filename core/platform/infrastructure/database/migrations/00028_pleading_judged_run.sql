-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION pg_temp.pleading_branch(stored TEXT) RETURNS TEXT AS $$
    SELECT CASE
        WHEN trimmed <> ''
         AND trimmed NOT IN ('HEAD', '@')
         AND trimmed !~ '[\x01-\x20\x7f-\x9f~^:?*\[\\]'
         AND trimmed !~ '\.\.|@\{|//|/\.|\.lock(/|$)|[/.]$|^[-/.]'
         AND trimmed !~ '[\u00ad\u0600-\u0605\u061c\u06dd\u070f\u180e\u200b-\u200f\u2028-\u202e\u2060-\u206f\ue000-\uf8ff\ufeff\ufff9-\ufffb\U000e0000-\U000e007f\U000f0000-\U0010ffff]'
        THEN trimmed
    END
    FROM (
        SELECT regexp_replace(stored, '^[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+|[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+$', '', 'g') AS trimmed
    ) AS cleaned
$$ LANGUAGE sql IMMUTABLE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pg_temp.run_branch_readable(recorded TEXT) RETURNS BOOLEAN AS $$
    SELECT recorded !~ '^[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]*$'
       AND recorded !~ '[\x00-\x1f\x7f-\x9f\u00ad\u0600-\u0605\u061c\u06dd\u070f\u180e\u200b-\u200f\u2028-\u202e\u2060-\u206f\ue000-\uf8ff\ufeff\ufff9-\ufffb\U000e0000-\U000e007f\U000f0000-\U0010ffff]'
$$ LANGUAGE sql IMMUTABLE;
-- +goose StatementEnd

ALTER TABLE pleadings ADD COLUMN run_branch TEXT;
ALTER TABLE pleadings ADD COLUMN run_started_at TIMESTAMPTZ;
ALTER TABLE pleadings ADD COLUMN version BIGINT NOT NULL DEFAULT 1;

ALTER TABLE pleadings ALTER COLUMN created_at DROP DEFAULT;
ALTER TABLE pleadings ALTER COLUMN updated_at DROP DEFAULT;
ALTER TABLE pleadings ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at::timestamptz;
ALTER TABLE pleadings ALTER COLUMN updated_at TYPE TIMESTAMPTZ USING updated_at::timestamptz;
UPDATE pleadings SET updated_at = created_at WHERE updated_at < created_at;

WITH judged AS (
    SELECT DISTINCT ON (p.id) p.id, c.branch, c.started_at::timestamptz AS started_at
    FROM pleadings AS p
    JOIN casefiles AS c
      ON c.project_id = p.project_id AND c.tenant_id = p.tenant_id AND c.commit_sha = p.commit_sha
    WHERE c.verdict_outcome IS NOT NULL
      AND c.verdict_outcome <> ''
      AND NOT c.is_fresh_evaluation
      AND pg_temp.run_branch_readable(c.branch)
    ORDER BY p.id, c.started_at DESC, c.created_at DESC, c.id
)
UPDATE pleadings AS p
SET run_branch = judged.branch, run_started_at = judged.started_at
FROM judged
WHERE judged.id = p.id;

UPDATE pleadings
SET source_branch = COALESCE(pg_temp.pleading_branch(source_branch), 'unknown'),
    target_branch = COALESCE(pg_temp.pleading_branch(target_branch), 'unknown');

UPDATE pleadings
SET run_branch = source_branch, run_started_at = created_at
WHERE run_branch IS NULL;

ALTER TABLE pleadings ALTER COLUMN run_branch SET NOT NULL;
ALTER TABLE pleadings ALTER COLUMN run_started_at SET NOT NULL;

WITH gap AS (
    SELECT '[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+' AS run
),
cleaned AS (
    SELECT p.id,
           title_cut.after_cut AS title,
           petitioner_cut.after_cut AS petitioner,
           regexp_replace(left(p.commit_sha, 200), '[\x01-\x20\x7f-\x9f\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+', '', 'g') AS commit_sha
    FROM pleadings AS p
    CROSS JOIN gap
    CROSS JOIN LATERAL (
        SELECT regexp_replace(regexp_replace(p.title, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS before_cut
    ) AS title_first
    CROSS JOIN LATERAL (
        SELECT regexp_replace(left(title_first.before_cut, 500),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS after_cut
    ) AS title_cut
    CROSS JOIN LATERAL (
        SELECT regexp_replace(regexp_replace(p.petitioner, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS before_cut
    ) AS petitioner_first
    CROSS JOIN LATERAL (
        SELECT regexp_replace(left(petitioner_first.before_cut, 200),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS after_cut
    ) AS petitioner_cut
)
UPDATE pleadings AS p
SET title = CASE WHEN cleaned.title = '' THEN '#' || p.number ELSE cleaned.title END,
    petitioner = cleaned.petitioner,
    commit_sha = CASE WHEN cleaned.commit_sha = '' THEN 'unknown' ELSE cleaned.commit_sha END
FROM cleaned
WHERE cleaned.id = p.id;

ALTER TABLE pleadings DROP COLUMN status;

CREATE INDEX idx_pleadings_last_amended ON pleadings (tenant_id, updated_at DESC, id);
