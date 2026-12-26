-- +goose Up

ALTER TABLE gavelspace_projects DROP COLUMN target_pattern;

ALTER TABLE gavelspaces ADD COLUMN version BIGINT NOT NULL DEFAULT 1;

ALTER TABLE gavelspace_projects DROP CONSTRAINT gavelspace_projects_gavelspace_fkey;

CREATE TEMPORARY TABLE gavelspace_renames ON COMMIT DROP AS
WITH gap AS (
    SELECT '[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+' AS run
),
cleaned AS (
    SELECT g.tenant_id, g.name AS original, c.final
    FROM gavelspaces AS g
    CROSS JOIN gap
    CROSS JOIN LATERAL (
        SELECT regexp_replace(regexp_replace(g.name, '[\x01-\x1f\x7f-\x9f]+', ' ', 'g'),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS before_cut
    ) AS first_trim
    CROSS JOIN LATERAL (
        SELECT regexp_replace(left(first_trim.before_cut, 100),
                              '^' || gap.run || '|' || gap.run || '$', '', 'g') AS after_cut
    ) AS second_trim
    CROSS JOIN LATERAL (
        SELECT second_trim.after_cut AS final
    ) AS c
),
counted AS (
    SELECT cleaned.*,
           count(*) OVER (PARTITION BY cleaned.tenant_id, cleaned.final) AS sharing,
           cleaned.final = cleaned.original AS untouched
    FROM cleaned
)
SELECT tenant_id,
       original,
       CASE
           WHEN final IN ('', '.', '..') OR (sharing > 1 AND NOT untouched)
               THEN left(final, 91) || '-' || left(md5(original), 8)
           ELSE final
       END AS final
FROM counted;

UPDATE gavelspace_projects AS stored
SET gavelspace_name = renames.final
FROM gavelspace_renames AS renames
WHERE stored.tenant_id = renames.tenant_id
  AND stored.gavelspace_name = renames.original
  AND renames.final <> renames.original;

UPDATE gavelspaces AS stored
SET name = renames.final
FROM gavelspace_renames AS renames
WHERE stored.tenant_id = renames.tenant_id
  AND stored.name = renames.original
  AND renames.final <> renames.original;

ALTER TABLE gavelspace_projects ADD CONSTRAINT gavelspace_projects_gavelspace_fkey
    FOREIGN KEY (tenant_id, gavelspace_name) REFERENCES gavelspaces(tenant_id, name) ON DELETE CASCADE;
