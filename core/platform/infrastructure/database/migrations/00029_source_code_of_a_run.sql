-- +goose Up

CREATE TABLE casefile_sources (
    casefile_id UUID  NOT NULL REFERENCES casefiles(id) ON DELETE CASCADE,
    file_path   TEXT  NOT NULL,
    content     BYTEA NOT NULL,
    PRIMARY KEY (casefile_id, file_path)
);

WITH stored AS (
    SELECT project_id,
           commit_sha,
           file_path AS stored_path,
           regexp_replace(regexp_replace(file_path, '(^|/)(\./)+', '\1', 'g'), '/+', '/', 'g') AS clean_path,
           content
    FROM source_blobs
),
acceptable AS (
    SELECT *
    FROM stored
    WHERE clean_path <> ''
      AND clean_path !~ '^/'
      AND clean_path !~ '(^|/)\.\.?(/|$)'
      AND clean_path !~ '[\x01-\x1f\x7f-\x9f]'
      AND octet_length(clean_path) <= 1024
)
INSERT INTO casefile_sources (casefile_id, file_path, content)
SELECT DISTINCT ON (run.id, acceptable.clean_path) run.id, acceptable.clean_path, acceptable.content
FROM casefiles AS run
JOIN acceptable ON acceptable.project_id = run.project_id AND acceptable.commit_sha = run.commit_sha
WHERE EXISTS (
    SELECT 1
    FROM findings
    WHERE findings.casefile_id = run.id
      AND findings.file_path IN (acceptable.stored_path, acceptable.clean_path)
)
ORDER BY run.id, acceptable.clean_path, acceptable.stored_path;

DROP TABLE source_blobs;

CREATE INDEX idx_findings_casefile_fingerprint ON findings (casefile_id, fingerprint);
DROP INDEX idx_findings_casefile;
