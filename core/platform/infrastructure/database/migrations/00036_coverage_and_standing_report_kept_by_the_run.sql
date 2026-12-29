-- +goose Up
ALTER TABLE casefiles ADD COLUMN covered_lines INTEGER;
ALTER TABLE casefiles ADD COLUMN total_lines INTEGER;

UPDATE casefiles AS c
SET covered_lines = summed.covered, total_lines = summed.total
FROM (
    SELECT e.casefile_id, SUM(cd.covered_lines) AS covered, SUM(cd.total_lines) AS total
    FROM evidences AS e
    JOIN coverage_data AS cd ON cd.evidence_id = e.id
    WHERE e.subtype = 'coverage'
    GROUP BY e.casefile_id
) AS summed
WHERE summed.casefile_id = c.id AND summed.total > 0 AND summed.covered BETWEEN 0 AND summed.total;

ALTER TABLE casefiles ADD CONSTRAINT casefiles_coverage_measured_together
    CHECK ((covered_lines IS NULL) = (total_lines IS NULL) AND (covered_lines IS NULL OR (total_lines > 0 AND covered_lines BETWEEN 0 AND total_lines)));

ALTER TABLE findings ADD COLUMN stands BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE findings AS f
SET stands = TRUE
WHERE f.id = (
    SELECT first.id FROM findings AS first
    WHERE first.casefile_id = f.casefile_id AND first.fingerprint = f.fingerprint
    ORDER BY CASE first.severity WHEN 'error' THEN 0 WHEN 'warning' THEN 1 WHEN 'note' THEN 2 ELSE 3 END,
             first.file_path COLLATE "C", first.line, first.tool COLLATE "C",
             first.rule_id COLLATE "C", first.message COLLATE "C", first.id
    LIMIT 1
);

CREATE INDEX idx_findings_standing ON findings (casefile_id, fingerprint) WHERE stands;
