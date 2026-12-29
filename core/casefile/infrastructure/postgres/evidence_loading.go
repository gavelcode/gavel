package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type storedEvidence struct {
	evidenceID  uuid.UUID
	subtype     evidence.Subtype
	source      string
	collectedAt string
}

type contentLoader func(context.Context, uuid.UUID, map[uuid.UUID]evidence.Content) error

func (r reading) eachRow(ctx context.Context, what, query string, args []any, scan func(*sql.Rows) error) (err error) {
	rows, err := r.transaction.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("query %s: %w", what, err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close %s: %w", what, closeErr)
		}
	}()
	for rows.Next() {
		if scanErr := scan(rows); scanErr != nil {
			return scanErr
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return fmt.Errorf("read %s: %w", what, rowsErr)
	}
	return nil
}

func (r reading) loadEvidences(ctx context.Context, caseFileID uuid.UUID) ([]casefileagg.Evidence, error) {
	stored, err := r.storedEvidences(ctx, caseFileID)
	if err != nil {
		return nil, err
	}
	contents, err := r.contentsOf(ctx, caseFileID, stored)
	if err != nil {
		return nil, err
	}
	evidences := make([]casefileagg.Evidence, 0, len(stored))
	for _, each := range stored {
		content, present := contents[each.evidenceID]
		if !present {
			return nil, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("evidence %s has no %s content stored", each.evidenceID, each.subtype))
		}
		collectedAt, err := database.ParseTime(each.collectedAt)
		if err != nil {
			return nil, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("evidence %s collected_at: %w", each.evidenceID, err))
		}
		named, err := evidence.NewSource(each.source)
		if err != nil {
			return nil, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("evidence %s source: %w", each.evidenceID, err))
		}
		held, err := casefileagg.ReconstituteEvidence(casefileagg.NewEvidenceID(each.evidenceID), each.subtype, named, content, collectedAt)
		if err != nil {
			return nil, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("reconstitute evidence %s: %w", each.evidenceID, err))
		}
		evidences = append(evidences, held)
	}
	return evidences, nil
}

func (r reading) storedEvidences(ctx context.Context, caseFileID uuid.UUID) ([]storedEvidence, error) {
	var stored []storedEvidence
	err := r.eachRow(ctx, "the evidences", `
		SELECT id, subtype, source, collected_at
		FROM evidences WHERE casefile_id = ?
		ORDER BY collected_at, id
	`, []any{caseFileID}, func(rows *sql.Rows) error {
		var each storedEvidence
		var subtype string
		if err := rows.Scan(&each.evidenceID, &subtype, &each.source, &each.collectedAt); err != nil {
			return fmt.Errorf("scan an evidence: %w", err)
		}
		var subtypeErr error
		each.subtype, subtypeErr = evidence.NewSubtype(subtype)
		if subtypeErr != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("evidence %s: %w", each.evidenceID, subtypeErr))
		}
		stored = append(stored, each)
		return nil
	})
	return stored, err
}

func (r reading) contentsOf(ctx context.Context, caseFileID uuid.UUID, stored []storedEvidence) (map[uuid.UUID]evidence.Content, error) {
	contents := make(map[uuid.UUID]evidence.Content, len(stored))
	subtypes := make(map[evidence.Subtype][]uuid.UUID)
	for _, each := range stored {
		subtypes[each.subtype] = append(subtypes[each.subtype], each.evidenceID)
	}
	loaders := r.loaders()
	for subtype, held := range subtypes {
		if subtype.IsFindingBased() {
			if err := r.loadFindingContents(ctx, caseFileID, subtype, held, contents); err != nil {
				return nil, fmt.Errorf("load the %s evidences: %w", subtype, err)
			}
			continue
		}
		load, known := loaders[subtype]
		if !known {
			return nil, fmt.Errorf("%w: subtype %s", errUnsupportedContent, subtype)
		}
		if err := load(ctx, caseFileID, contents); err != nil {
			return nil, fmt.Errorf("load the %s evidences: %w", subtype, err)
		}
	}
	return contents, nil
}

func (r reading) loaders() map[evidence.Subtype]contentLoader {
	return map[evidence.Subtype]contentLoader{
		evidence.SubtypeCoverage:        r.loadCoverageContents,
		evidence.SubtypeNewCodeCoverage: r.loadNewCodeCoverageContents,
		evidence.SubtypeArchitecture:    r.loadArchitectureContents,
		evidence.SubtypeToolExecution:   r.loadToolExecutionContents,
		evidence.SubtypeLicense:         r.loadLicenseContents,
	}
}

func (r reading) loadFindingContents(ctx context.Context, caseFileID uuid.UUID, subtype evidence.Subtype, held []uuid.UUID, contents map[uuid.UUID]evidence.Content) error {
	byEvidence := make(map[uuid.UUID][]finding.Finding, len(held))
	err := r.eachRow(ctx, "the findings", `
		SELECT f.evidence_id, f.tool, f.rule_id, f.severity, f.file_path, f.line, f.message, f.fingerprint, f.provenance
		FROM findings f JOIN evidences e ON e.id = f.evidence_id
		WHERE f.casefile_id = ? AND e.subtype = ?
		ORDER BY f.id
	`, []any{caseFileID, subtype.String()}, func(rows *sql.Rows) error {
		var evidenceID uuid.UUID
		var tool, ruleID, severityStr, filePath, message, fingerprint, provenanceStr string
		var line int
		if err := rows.Scan(&evidenceID, &tool, &ruleID, &severityStr, &filePath, &line, &message, &fingerprint, &provenanceStr); err != nil {
			return fmt.Errorf("scan a finding: %w", err)
		}
		found, err := findingOf(tool, ruleID, severityStr, filePath, line, message, fingerprint, provenanceStr)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), err)
		}
		byEvidence[evidenceID] = append(byEvidence[evidenceID], found)
		return nil
	})
	if err != nil {
		return err
	}
	for _, evidenceID := range held {
		content, err := finding.NewContent(subtype, byEvidence[evidenceID])
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("evidence %s: %w", evidenceID, err))
		}
		contents[evidenceID] = content
	}
	return nil
}

func findingOf(tool, ruleID, severityStr, filePath string, line int, message, fingerprint, provenanceStr string) (finding.Finding, error) {
	provenance, err := evidence.NewProvenance(provenanceStr)
	if err != nil {
		return finding.Finding{}, fmt.Errorf("provenance of a finding: %w", err)
	}
	severity, err := finding.NewSeverity(severityStr)
	if err != nil {
		return finding.Finding{}, fmt.Errorf("severity of a finding: %w", err)
	}
	fingerprintID, err := finding.NewFingerprintID(fingerprint)
	if err != nil {
		return finding.Finding{}, fmt.Errorf("fingerprint of a finding: %w", err)
	}
	found, err := finding.NewFinding(tool, ruleID, severity, filePath, line, message, fingerprintID)
	if err != nil {
		return finding.Finding{}, fmt.Errorf("a stored finding: %w", err)
	}
	return found.WithProvenance(provenance), nil
}

type coverageTotals struct {
	total, covered int
	untested       []string
}

func (r reading) loadCoverageContents(ctx context.Context, caseFileID uuid.UUID, contents map[uuid.UUID]evidence.Content) error {
	totals, err := r.coverageTotals(ctx, caseFileID)
	if err != nil {
		return err
	}
	byLanguage, err := r.coverageByLanguage(ctx, caseFileID)
	if err != nil {
		return err
	}
	for evidenceID, current := range totals {
		content, err := coverage.NewContent(current.total, current.covered, byLanguage[evidenceID], coverage.Untested(current.untested...))
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("coverage content: %w", err))
		}
		contents[evidenceID] = content
	}
	return nil
}

func (r reading) coverageTotals(ctx context.Context, caseFileID uuid.UUID) (map[uuid.UUID]coverageTotals, error) {
	totals := make(map[uuid.UUID]coverageTotals)
	err := r.eachRow(ctx, "the coverage", `
		SELECT c.evidence_id, c.total_lines, c.covered_lines, c.untested_files
		FROM coverage_data c JOIN evidences e ON e.id = c.evidence_id
		WHERE e.casefile_id = ?
	`, []any{caseFileID}, func(rows *sql.Rows) error {
		var evidenceID uuid.UUID
		var current coverageTotals
		var untestedColumn *string
		if err := rows.Scan(&evidenceID, &current.total, &current.covered, &untestedColumn); err != nil {
			return fmt.Errorf("scan the coverage: %w", err)
		}
		files, err := fileListFrom(untestedColumn)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("untested files: %w", err))
		}
		current.untested = files
		totals[evidenceID] = current
		return nil
	})
	return totals, err
}

func (r reading) coverageByLanguage(ctx context.Context, caseFileID uuid.UUID) (map[uuid.UUID][]coverage.LanguageStats, error) {
	byLanguage := make(map[uuid.UUID][]coverage.LanguageStats)
	err := r.eachRow(ctx, "the coverage by language", `
		SELECT l.evidence_id, l.language, l.total_lines, l.covered_lines
		FROM coverage_by_language l JOIN evidences e ON e.id = l.evidence_id
		WHERE e.casefile_id = ?
		ORDER BY l.id
	`, []any{caseFileID}, func(rows *sql.Rows) error {
		var evidenceID uuid.UUID
		var name string
		var total, covered int
		if err := rows.Scan(&evidenceID, &name, &total, &covered); err != nil {
			return fmt.Errorf("scan the coverage of a language: %w", err)
		}
		named, err := language.NewLanguage(name)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("language of the coverage: %w", err))
		}
		stats, err := coverage.NewLanguageStats(named, total, covered)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("coverage of a language: %w", err))
		}
		byLanguage[evidenceID] = append(byLanguage[evidenceID], stats)
		return nil
	})
	return byLanguage, err
}

func (r reading) loadNewCodeCoverageContents(ctx context.Context, caseFileID uuid.UUID, contents map[uuid.UUID]evidence.Content) error {
	return r.eachRow(ctx, "the new code coverage", `
		SELECT n.evidence_id, n.covered_lines, n.coverable_lines, n.unmeasured_files, n.uncovered_files
		FROM new_code_coverage_data n JOIN evidences e ON e.id = n.evidence_id
		WHERE e.casefile_id = ?
	`, []any{caseFileID}, func(rows *sql.Rows) error {
		var evidenceID uuid.UUID
		var coveredLines, coverableLines int
		var unmeasured, uncovered *string
		if err := rows.Scan(&evidenceID, &coveredLines, &coverableLines, &unmeasured, &uncovered); err != nil {
			return fmt.Errorf("scan the new code coverage: %w", err)
		}
		files, err := fileListFrom(unmeasured)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("unmeasured files: %w", err))
		}
		notCovered, err := fileListFrom(uncovered)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("uncovered files: %w", err))
		}
		content, err := coverage.NewPatchContent(coveredLines, coverableLines, coverage.NotMeasured(files...), coverage.Uncovered(notCovered...))
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("new code coverage evidence: %w", err))
		}
		contents[evidenceID] = content
		return nil
	})
}

func (r reading) loadArchitectureContents(ctx context.Context, caseFileID uuid.UUID, contents map[uuid.UUID]evidence.Content) error {
	byEvidence := make(map[uuid.UUID][]architecture.Violation)
	err := r.eachRow(ctx, "the architecture violations", `
		SELECT a.evidence_id, a.rule, a.source_pkg, a.target_pkg, a.source_layer, a.target_layer, a.message
		FROM architecture_violations a JOIN evidences e ON e.id = a.evidence_id
		WHERE e.casefile_id = ? ORDER BY a.id
	`, []any{caseFileID}, func(rows *sql.Rows) error {
		var evidenceID uuid.UUID
		var rule, sourcePkg, targetPkg, sourceLayer, targetLayer, message string
		if err := rows.Scan(&evidenceID, &rule, &sourcePkg, &targetPkg, &sourceLayer, &targetLayer, &message); err != nil {
			return fmt.Errorf("scan an architecture violation: %w", err)
		}
		violation, err := architecture.NewViolation(rule, sourcePkg, targetPkg, message, architecture.BetweenLayers(sourceLayer, targetLayer))
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("an architecture violation: %w", err))
		}
		byEvidence[evidenceID] = append(byEvidence[evidenceID], violation)
		return nil
	})
	if err != nil {
		return err
	}
	return r.fillContents(ctx, caseFileID, evidence.SubtypeArchitecture, contents, func(evidenceID uuid.UUID) (evidence.Content, error) {
		content, err := architecture.NewContent(byEvidence[evidenceID])
		if err != nil {
			return nil, fmt.Errorf("architecture content: %w", err)
		}
		return content, nil
	})
}

func (r reading) loadToolExecutionContents(ctx context.Context, caseFileID uuid.UUID, contents map[uuid.UUID]evidence.Content) error {
	byEvidence := make(map[uuid.UUID][]toolexecution.Failure)
	err := r.eachRow(ctx, "the tool failures", `
		SELECT t.evidence_id, t.tool, t.reason, t.degraded, t.provenance
		FROM tool_execution_failures t JOIN evidences e ON e.id = t.evidence_id
		WHERE e.casefile_id = ? ORDER BY t.id
	`, []any{caseFileID}, func(rows *sql.Rows) error {
		var evidenceID uuid.UUID
		var tool, reason, provenanceStr string
		var degraded bool
		if err := rows.Scan(&evidenceID, &tool, &reason, &degraded, &provenanceStr); err != nil {
			return fmt.Errorf("scan a tool failure: %w", err)
		}
		provenance, err := evidence.NewProvenance(provenanceStr)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("provenance of a tool failure: %w", err))
		}
		failed, err := newToolFailure(tool, reason, degraded)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), err)
		}
		byEvidence[evidenceID] = append(byEvidence[evidenceID], failed.WithProvenance(provenance))
		return nil
	})
	if err != nil {
		return err
	}
	return r.fillContents(ctx, caseFileID, evidence.SubtypeToolExecution, contents, func(evidenceID uuid.UUID) (evidence.Content, error) {
		content, err := toolexecution.NewContent(byEvidence[evidenceID])
		if err != nil {
			return nil, fmt.Errorf("tool execution content: %w", err)
		}
		return content, nil
	})
}

func (r reading) loadLicenseContents(ctx context.Context, caseFileID uuid.UUID, contents map[uuid.UUID]evidence.Content) error {
	byEvidence := make(map[uuid.UUID][]license.Dependency)
	err := r.eachRow(ctx, "the license dependencies", `
		SELECT l.evidence_id, l.name, l.version, l.license
		FROM license_dependencies l JOIN evidences e ON e.id = l.evidence_id
		WHERE e.casefile_id = ? ORDER BY l.id
	`, []any{caseFileID}, func(rows *sql.Rows) error {
		var evidenceID uuid.UUID
		var name, version, licenseName string
		if err := rows.Scan(&evidenceID, &name, &version, &licenseName); err != nil {
			return fmt.Errorf("scan a license dependency: %w", err)
		}
		dependency, err := license.NewDependency(name, version, licenseName)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("a license dependency: %w", err))
		}
		byEvidence[evidenceID] = append(byEvidence[evidenceID], dependency)
		return nil
	})
	if err != nil {
		return err
	}
	return r.fillContents(ctx, caseFileID, evidence.SubtypeLicense, contents, func(evidenceID uuid.UUID) (evidence.Content, error) {
		content, err := license.NewContent(byEvidence[evidenceID])
		if err != nil {
			return nil, fmt.Errorf("license content: %w", err)
		}
		return content, nil
	})
}

func (r reading) fillContents(ctx context.Context, caseFileID uuid.UUID, subtype evidence.Subtype, contents map[uuid.UUID]evidence.Content, build func(uuid.UUID) (evidence.Content, error)) error {
	var held []uuid.UUID
	err := r.eachRow(ctx, "the evidence ids", `SELECT id FROM evidences WHERE casefile_id = ? AND subtype = ?`, []any{caseFileID, subtype.String()}, func(rows *sql.Rows) error {
		var evidenceID uuid.UUID
		if err := rows.Scan(&evidenceID); err != nil {
			return fmt.Errorf("scan an evidence id: %w", err)
		}
		held = append(held, evidenceID)
		return nil
	})
	if err != nil {
		return err
	}
	for _, evidenceID := range held {
		content, err := build(evidenceID)
		if err != nil {
			return database.Unreadable("case file "+caseFileID.String(), err)
		}
		contents[evidenceID] = content
	}
	return nil
}
