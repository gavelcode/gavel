-- +goose Up

ALTER TABLE project_baselines ALTER COLUMN fingerprints SET DEFAULT '{}';

UPDATE project_baselines pb
SET fingerprints = CASE jsonb_typeof(pb.fingerprints)
    WHEN 'null' THEN '{}'::jsonb
    WHEN 'array' THEN
        CASE WHEN jsonb_array_length(pb.fingerprints) = 0 THEN '{"code_quality": []}'::jsonb
        ELSE (
            SELECT jsonb_object_agg(filed.subtype, filed.fingerprints)
            FROM (
                SELECT COALESCE(latest.subtype, 'code_quality') AS subtype,
                       jsonb_agg(DISTINCT entry.value ORDER BY entry.value) AS fingerprints
                FROM jsonb_array_elements_text(pb.fingerprints) AS entry(value)
                LEFT JOIN (
                    SELECT DISTINCT ON (f.fingerprint) f.fingerprint, e.subtype
                    FROM findings f
                    JOIN evidences e ON e.id = f.evidence_id
                    JOIN casefiles c ON c.id = f.casefile_id
                    WHERE f.project_id = pb.project_id
                    ORDER BY f.fingerprint, c.started_at DESC, f.id DESC
                ) latest ON latest.fingerprint = entry.value
                GROUP BY COALESCE(latest.subtype, 'code_quality')
            ) filed
        ) END
    ELSE pb.fingerprints
END;
