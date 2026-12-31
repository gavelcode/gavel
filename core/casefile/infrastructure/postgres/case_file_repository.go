package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	errUnsupportedContent = failure.New("evidence content cannot be stored", failure.Internal)
)

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) inTransaction(ctx context.Context, work func(transaction *database.Tx) error) error {
	if err := database.Within(ctx, r.db, func(_ context.Context, transaction *database.Tx) error {
		return work(transaction)
	}); err != nil {
		return fmt.Errorf("work of the case file in a transaction: %w", err)
	}
	return nil
}

func (r *Repository) Save(ctx context.Context, caseFile casefileagg.CaseFile) error {
	return r.inTransaction(ctx, func(transaction *database.Tx) error {
		return r.saveAll(ctx, transaction, caseFile)
	})
}

func (r *Repository) saveAll(ctx context.Context, transaction *database.Tx, caseFile casefileagg.CaseFile) error {
	if err := r.upsertCaseFile(ctx, transaction, caseFile); err != nil {
		return fmt.Errorf("upsert casefile: %w", err)
	}

	statuses, err := findingStatusesOf(caseFile)
	if err != nil {
		return err
	}
	held, err := heldEvidenceIDs(ctx, transaction, caseFile.ID().UUID())
	if err != nil {
		return err
	}
	var unsaved []casefileagg.Evidence
	for _, ev := range caseFile.Evidences() {
		if !held[ev.ID().UUID()] {
			unsaved = append(unsaved, ev)
		}
	}
	for _, ev := range unsaved {
		if err := r.saveEvidence(ctx, transaction, caseFile.ID().UUID(), caseFile.ProjectID().UUID(), statuses, ev); err != nil {
			return fmt.Errorf("save evidence %s: %w", ev.ID(), err)
		}
	}

	_, judged := caseFile.Verdict()
	if len(unsaved) > 0 || judged {
		if err := r.markStandingReports(ctx, transaction, caseFile); err != nil {
			return err
		}
	}

	if verdict, ok := caseFile.Verdict(); ok {
		if err := r.markFindings(ctx, transaction, caseFile.ID().UUID(), statuses); err != nil {
			return err
		}
		if err := r.saveRulings(ctx, transaction, caseFile.ID().UUID(), verdict); err != nil {
			return fmt.Errorf("save rulings: %w", err)
		}
	}

	return nil
}

func heldEvidenceIDs(ctx context.Context, transaction *database.Tx, caseFileID uuid.UUID) (held map[uuid.UUID]bool, err error) {
	rows, err := transaction.QueryContext(ctx, "SELECT id FROM evidences WHERE casefile_id = ?", caseFileID)
	if err != nil {
		return nil, fmt.Errorf("find the evidence the case file already holds: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			held, err = nil, errors.Join(err, fmt.Errorf("close the evidence the case file already holds: %w", closeErr))
		}
	}()
	held = make(map[uuid.UUID]bool)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan the evidence the case file already holds: %w", err)
		}
		held[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the evidence the case file already holds: %w", err)
	}
	return held, nil
}

func (r *Repository) upsertCaseFile(ctx context.Context, transaction *database.Tx, caseFile casefileagg.CaseFile) error {
	var verdictOutcome, verdictEvaluatedAt any
	if v, ok := caseFile.Verdict(); ok {
		verdictOutcome = v.Outcome().String()
		verdictEvaluatedAt = v.EvaluatedAt().UTC().Format(time.RFC3339)
	}

	counts := changeCountsOf(caseFile)
	distinct, err := caseFile.Findings()
	if err != nil {
		return fmt.Errorf("count the findings of the case file: %w", err)
	}
	run, err := coverageOfTheRun(caseFile)
	if err != nil {
		return err
	}
	total, err := findingsOfTheRun(caseFile, len(distinct))
	if err != nil {
		return err
	}
	notLookedAt, err := notLookedAtColumn(caseFile.NotLookedAt())
	if err != nil {
		return err
	}
	var result sql.Result
	if caseFile.Version() == 0 {
		result, err = r.insertCaseFile(ctx, transaction, caseFile, verdictOutcome, verdictEvaluatedAt, total, counts, run, notLookedAt)
	} else {
		result, err = transaction.ExecContext(ctx, `
			UPDATE casefiles
			SET verdict_outcome = ?, verdict_evaluated_at = ?, total_findings = ?,
			    new_findings = ?, existing_findings = ?, resolved_findings = ?, compared = ?,
			    is_fresh_evaluation = ?, baseline_takes_what_was_seen = ?, baseline_takes_coverage = ?, not_looked_at = ?,
			    covered_lines = ?, total_lines = ?, version = version + 1
			WHERE id = ? AND tenant_id = ? AND version = ?
		`, verdictOutcome, verdictEvaluatedAt, total,
			counts.new, counts.existing, counts.resolved, counts.compared, caseFile.IsAbsolute(),
			caseFile.WhatWasSeenMayBecomeTheBaseline(), caseFile.CoverageMayBecomeTheBaseline(), notLookedAt,
			run.covered, run.total,
			caseFile.ID().UUID(), caseFile.TenantID().UUID(), caseFile.Version())
	}
	if err != nil {
		if database.IsUniqueViolation(err, "casefiles_") {
			return fmt.Errorf("case file %s: %w", caseFile.ID(), casefileagg.ErrConcurrentUpdate)
		}
		return fmt.Errorf("write casefile: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count written casefiles: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("case file %s at version %d: %w", caseFile.ID(), caseFile.Version(), casefileagg.ErrConcurrentUpdate)
	}
	return nil
}

func (r *Repository) insertCaseFile(ctx context.Context, transaction *database.Tx, caseFile casefileagg.CaseFile, verdictOutcome, verdictEvaluatedAt, total any, counts changeCounts, run coverageCounts, notLookedAt any) (sql.Result, error) {
	pattern, excludes, err := scopeColumns(caseFile)
	if err != nil {
		return nil, err
	}
	result, err := transaction.ExecContext(ctx, `
		INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at,
		                       verdict_outcome, verdict_evaluated_at,
		                       total_findings, new_findings, existing_findings, resolved_findings, compared,
		                       is_fresh_evaluation, scope_pattern, scope_excludes,
		                       baseline_takes_what_was_seen, baseline_takes_coverage, not_looked_at, covered_lines, total_lines, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
	`, caseFile.ID().UUID(), caseFile.ProjectID().UUID(), caseFile.TenantID().UUID(), caseFile.CommitSHA().String(), caseFile.Branch().String(),
		storedMoment(caseFile.StartedAt()), storedMoment(caseFile.CommitSeenAt()),
		verdictOutcome, verdictEvaluatedAt,
		total, counts.new, counts.existing, counts.resolved, counts.compared,
		caseFile.IsAbsolute(), pattern, excludes,
		caseFile.WhatWasSeenMayBecomeTheBaseline(), caseFile.CoverageMayBecomeTheBaseline(), notLookedAt, run.covered, run.total)
	if err != nil {
		return nil, fmt.Errorf("insert casefile: %w", err)
	}
	return result, nil
}

type coverageCounts struct {
	covered, total sql.NullInt64
}

func coverageOfTheRun(caseFile casefileagg.CaseFile) (coverageCounts, error) {
	content, measured, err := caseFile.Coverage()
	if err != nil {
		return coverageCounts{}, fmt.Errorf("count the coverage of the case file: %w", err)
	}
	if !measured {
		return coverageCounts{}, nil
	}
	return coverageCounts{
		covered: sql.NullInt64{Int64: int64(content.CoveredLines()), Valid: true},
		total:   sql.NullInt64{Int64: int64(content.TotalLines()), Valid: true},
	}, nil
}

func findingsOfTheRun(caseFile casefileagg.CaseFile, distinct int) (any, error) {
	observed, err := caseFile.Observed()
	if err != nil {
		return nil, fmt.Errorf("observe the findings of the case file: %w", err)
	}
	if !observed.Findings().IsKnown() {
		return nil, nil
	}
	return distinct, nil
}

type changeCounts struct {
	new, existing, resolved int
	compared                bool
}

func changeCountsOf(caseFile casefileagg.CaseFile) changeCounts {
	found, compared := caseFile.Changes()
	if !compared {
		return changeCounts{}
	}
	return changeCounts{new: found.NewCount(), existing: found.ExistingCount(), resolved: found.ResolvedCount(), compared: true}
}

type findingStatuses struct {
	found        changes.Changes
	compared     bool
	fingerprints []string
}

func findingStatusesOf(caseFile casefileagg.CaseFile) (findingStatuses, error) {
	found, compared := caseFile.Changes()
	held, err := caseFile.Findings()
	if err != nil {
		return findingStatuses{}, fmt.Errorf("list the findings of the case file: %w", err)
	}
	fingerprints := make([]string, 0, len(held))
	for _, each := range held {
		fingerprints = append(fingerprints, each.ID().Value())
	}
	return findingStatuses{found: found, compared: compared, fingerprints: fingerprints}, nil
}

func (statuses findingStatuses) of(fingerprint string) changes.Status {
	if !statuses.compared {
		return changes.StatusNotCompared
	}
	return statuses.found.StatusOf(fingerprint)
}

func (r *Repository) markFindings(ctx context.Context, transaction *database.Tx, caseFileID uuid.UUID, statuses findingStatuses) error {
	if !statuses.compared {
		notCompared := changes.StatusNotCompared.String()
		if _, err := transaction.ExecContext(ctx, `UPDATE findings SET status = ? WHERE casefile_id = ? AND status <> ?`, notCompared, caseFileID, notCompared); err != nil {
			return fmt.Errorf("mark the findings as not compared: %w", err)
		}
		return nil
	}
	given := make([]string, 0, len(statuses.fingerprints))
	for _, fingerprint := range statuses.fingerprints {
		given = append(given, statuses.of(fingerprint).String())
	}
	if _, err := transaction.ExecContext(ctx, `
		UPDATE findings f
		SET status = given.status
		FROM unnest(?::text[], ?::text[]) AS given(fingerprint, status)
		WHERE f.casefile_id = ? AND f.fingerprint = given.fingerprint
	`, statuses.fingerprints, given, caseFileID); err != nil {
		return fmt.Errorf("mark the findings as new or existing: %w", err)
	}
	return nil
}

func (r *Repository) markStandingReports(ctx context.Context, transaction *database.Tx, caseFile casefileagg.CaseFile) error {
	chosen, err := caseFile.Findings()
	if err != nil {
		return fmt.Errorf("list the findings of the case file: %w", err)
	}
	if len(chosen) == 0 {
		return nil
	}
	fingerprints := make([]string, 0, len(chosen))
	severities := make([]string, 0, len(chosen))
	paths := make([]string, 0, len(chosen))
	lines := make([]int32, 0, len(chosen))
	tools := make([]string, 0, len(chosen))
	rules := make([]string, 0, len(chosen))
	messages := make([]string, 0, len(chosen))
	for _, each := range chosen {
		fingerprints = append(fingerprints, each.ID().Value())
		severities = append(severities, each.Severity().String())
		paths = append(paths, each.FilePath())
		lines = append(lines, int32(each.Line()))
		tools = append(tools, each.Tool())
		rules = append(rules, each.RuleID())
		messages = append(messages, each.Message())
	}
	if _, err := transaction.ExecContext(ctx, `
		UPDATE findings f
		SET stands = (f.id = (
			SELECT MIN(held.id) FROM findings held
			WHERE held.casefile_id = f.casefile_id AND held.fingerprint = chosen.fingerprint
			  AND held.severity = chosen.severity AND held.file_path = chosen.file_path AND held.line = chosen.line
			  AND held.tool = chosen.tool AND held.rule_id = chosen.rule_id AND held.message = chosen.message))
		FROM unnest(?::text[], ?::text[], ?::text[], ?::integer[], ?::text[], ?::text[], ?::text[])
		     AS chosen(fingerprint, severity, file_path, line, tool, rule_id, message)
		WHERE f.casefile_id = ? AND f.fingerprint = chosen.fingerprint
	`, fingerprints, severities, paths, lines, tools, rules, messages, caseFile.ID().UUID()); err != nil {
		return fmt.Errorf("mark the report that stands for each finding: %w", err)
	}
	return nil
}

func (r *Repository) ReplaceEarlierRuns(ctx context.Context, judged casefileagg.CaseFile) error {
	if _, isJudged := judged.Verdict(); !isJudged {
		return fmt.Errorf("%w: only a judged run replaces the earlier ones", casefileagg.ErrNotJudged)
	}
	return r.inTransaction(ctx, func(transaction *database.Tx) error {
		if _, err := transaction.ExecContext(ctx, `
			SELECT pg_advisory_xact_lock(hashtext(? || '/' || ? || '/' || ? || '/' || ?))
		`, judged.TenantID().String(), judged.ProjectID().String(), judged.CommitSHA().String(), judged.Branch().String()); err != nil {
			return fmt.Errorf("serialize the judged runs of one commit and branch: %w", err)
		}
		var stored int
		if err := transaction.QueryRowContext(ctx, `
			SELECT count(*) FROM casefiles WHERE id = ? AND tenant_id = ? AND verdict_outcome IS NOT NULL
		`, judged.ID().UUID(), judged.TenantID().UUID()).Scan(&stored); err != nil {
			return fmt.Errorf("find the judged run: %w", err)
		}
		if stored == 0 {
			return fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, judged.ID())
		}
		if _, err := transaction.ExecContext(ctx, `
			UPDATE casefiles AS winner
			SET commit_seen_at = LEAST(winner.commit_seen_at, (
			    SELECT min(seen.commit_seen_at) FROM casefiles seen
			    WHERE seen.tenant_id = winner.tenant_id AND seen.project_id = winner.project_id
			      AND seen.commit_sha = winner.commit_sha AND seen.branch = winner.branch
			      AND seen.is_fresh_evaluation = winner.is_fresh_evaluation))
			FROM casefiles kept
			WHERE kept.id = ?
			  AND winner.tenant_id = kept.tenant_id AND winner.project_id = kept.project_id
			  AND winner.commit_sha = kept.commit_sha AND winner.branch = kept.branch
			  AND winner.is_fresh_evaluation = kept.is_fresh_evaluation
			  AND winner.verdict_outcome IS NOT NULL
			  AND winner.id = (
			      SELECT last.id FROM casefiles last
			      WHERE last.tenant_id = kept.tenant_id AND last.project_id = kept.project_id
			        AND last.commit_sha = kept.commit_sha AND last.branch = kept.branch
			        AND last.is_fresh_evaluation = kept.is_fresh_evaluation
			        AND last.verdict_outcome IS NOT NULL
			      ORDER BY `+newestRunFirst("last")+`
			      LIMIT 1)
		`, judged.ID().UUID()); err != nil {
			return fmt.Errorf("keep the earliest moment the commit was seen: %w", err)
		}
		_, err := transaction.ExecContext(ctx, `
			DELETE FROM casefiles c
			USING casefiles kept
			WHERE kept.id = ?
			  AND c.tenant_id = kept.tenant_id AND c.project_id = kept.project_id
			  AND c.commit_sha = kept.commit_sha AND c.branch = kept.branch
			  AND c.is_fresh_evaluation = kept.is_fresh_evaluation
			  AND c.verdict_outcome IS NOT NULL
			  AND c.id <> (
			      SELECT last.id FROM casefiles last
			      WHERE last.tenant_id = kept.tenant_id AND last.project_id = kept.project_id
			        AND last.commit_sha = kept.commit_sha AND last.branch = kept.branch
			        AND last.is_fresh_evaluation = kept.is_fresh_evaluation
			        AND last.verdict_outcome IS NOT NULL
			      ORDER BY `+newestRunFirst("last")+`
			      LIMIT 1)
		`, judged.ID().UUID())
		if err != nil {
			return fmt.Errorf("delete the earlier judged runs: %w", err)
		}
		return nil
	})
}

func (r *Repository) DeleteAbandonedRuns(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, deadline casefilevo.AbandonmentDeadline) error {
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM casefiles
		WHERE tenant_id = ? AND project_id = ?
		  AND verdict_outcome IS NULL
		  AND created_at <= ?
	`, tenantID.UUID(), projectID.UUID(), storedMoment(deadline.OpenedUntil()))
	if err != nil {
		return fmt.Errorf("delete the abandoned runs: %w", err)
	}
	return nil
}

func (r *Repository) saveEvidence(ctx context.Context, transaction *database.Tx, caseFileID, projectID uuid.UUID, statuses findingStatuses, evidenceItem casefileagg.Evidence) error {
	result, err := transaction.ExecContext(ctx, `
		INSERT INTO evidences (id, casefile_id, subtype, source, collected_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET id = evidences.id
		WHERE evidences.casefile_id = excluded.casefile_id
	`, evidenceItem.ID().UUID(), caseFileID, evidenceItem.Subtype().String(), evidenceItem.Source().String(),
		evidenceItem.CollectedAt().UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("insert evidence %s: %w", evidenceItem.ID(), err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count the rows of evidence %s: %w", evidenceItem.ID(), err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s", casefileagg.ErrEvidenceTaken, evidenceItem.ID())
	}

	return r.saveEvidenceContent(ctx, transaction, evidenceItem.ID().UUID(), caseFileID, projectID, statuses, evidenceItem.Content())
}

func (r *Repository) saveEvidenceContent(ctx context.Context, transaction *database.Tx, evidenceID, caseFileID, projectID uuid.UUID, statuses findingStatuses, content evidence.Content) error {
	switch typedContent := content.(type) {
	case finding.Content:
		return r.saveFindings(ctx, transaction, evidenceID, caseFileID, projectID, statuses, typedContent)
	case coverage.Content:
		return r.saveCoverage(ctx, transaction, evidenceID, typedContent)
	case coverage.PatchContent:
		return r.saveNewCodeCoverage(ctx, transaction, evidenceID, typedContent)
	case architecture.Content:
		return r.saveArchViolations(ctx, transaction, evidenceID, typedContent)
	case toolexecution.Content:
		return r.saveToolExecutions(ctx, transaction, evidenceID, typedContent)
	case license.Content:
		return r.saveLicenseDependencies(ctx, transaction, evidenceID, typedContent)
	}
	return fmt.Errorf("%w: %T", errUnsupportedContent, content)
}

func (r *Repository) saveFindings(ctx context.Context, transaction *database.Tx, evidenceID, caseFileID, projectID uuid.UUID, statuses findingStatuses, fc finding.Content) error {
	if _, err := transaction.ExecContext(ctx, "DELETE FROM findings WHERE evidence_id = ?", evidenceID); err != nil {
		return fmt.Errorf("clear existing findings: %w", err)
	}
	for _, fin := range fc.Findings() {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO findings (evidence_id, casefile_id, project_id,
			                                tool, rule_id, severity, file_path, line,
			                                message, fingerprint, status, provenance)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, evidenceID, caseFileID, projectID,
			fin.Tool(), fin.RuleID(), fin.Severity().String(),
			fin.FilePath(), fin.Line(), fin.Message(), fin.ID().Value(), statuses.of(fin.ID().Value()).String(), fin.Provenance().String())
		if err != nil {
			return fmt.Errorf("insert finding %s: %w", fin.ID().Value(), err)
		}
	}
	return nil
}

func (r *Repository) saveCoverage(ctx context.Context, transaction *database.Tx, evidenceID uuid.UUID, covContent coverage.Content) error {
	untested, err := fileListColumn(covContent.UntestedFiles())
	if err != nil {
		return err
	}
	_, err = transaction.ExecContext(ctx, `
		INSERT INTO coverage_data (evidence_id, total_lines, covered_lines, untested_files)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(evidence_id) DO NOTHING
	`, evidenceID, covContent.TotalLines(), covContent.CoveredLines(), untested)
	if err != nil {
		return fmt.Errorf("insert coverage: %w", err)
	}

	if _, err := transaction.ExecContext(ctx, "DELETE FROM coverage_by_language WHERE evidence_id = ?", evidenceID); err != nil {
		return fmt.Errorf("clear existing coverage by language: %w", err)
	}
	for _, ofLanguage := range covContent.ByLanguage() {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO coverage_by_language (evidence_id, language, total_lines, covered_lines)
			VALUES (?, ?, ?, ?)
		`, evidenceID, ofLanguage.Language().String(), ofLanguage.TotalLines(), ofLanguage.CoveredLines())
		if err != nil {
			return fmt.Errorf("insert coverage of %s: %w", ofLanguage.Language(), err)
		}
	}
	return nil
}

func (r *Repository) saveNewCodeCoverage(ctx context.Context, transaction *database.Tx, evidenceID uuid.UUID, ncc coverage.PatchContent) error {
	unmeasured, err := fileListColumn(ncc.UnmeasuredFiles())
	if err != nil {
		return err
	}
	uncovered, err := fileListColumn(ncc.UncoveredFiles())
	if err != nil {
		return err
	}
	_, err = transaction.ExecContext(ctx, `
		INSERT INTO new_code_coverage_data (evidence_id, covered_lines, coverable_lines, unmeasured_files, uncovered_files)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(evidence_id) DO NOTHING
	`, evidenceID, ncc.CoveredLines(), ncc.CoverableLines(), unmeasured, uncovered)
	if err != nil {
		return fmt.Errorf("insert coverage of the new code: %w", err)
	}
	return nil
}

func (r *Repository) saveArchViolations(ctx context.Context, transaction *database.Tx, evidenceID uuid.UUID, ac architecture.Content) error {
	if _, err := transaction.ExecContext(ctx, "DELETE FROM architecture_violations WHERE evidence_id = ?", evidenceID); err != nil {
		return fmt.Errorf("clear existing violations: %w", err)
	}
	for _, violation := range ac.Violations() {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO architecture_violations (evidence_id, rule, source_pkg, target_pkg, source_layer, target_layer, message)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, evidenceID, violation.Rule(), violation.SourcePkg(), violation.TargetPkg(), violation.Layers().Source(), violation.Layers().Target(), violation.Message())
		if err != nil {
			return fmt.Errorf("insert architecture violation of rule %s: %w", violation.Rule(), err)
		}
	}
	return nil
}

func (r *Repository) saveToolExecutions(ctx context.Context, transaction *database.Tx, evidenceID uuid.UUID, tec toolexecution.Content) error {
	if _, err := transaction.ExecContext(ctx, "DELETE FROM tool_execution_failures WHERE evidence_id = ?", evidenceID); err != nil {
		return fmt.Errorf("clear existing tool execution failures: %w", err)
	}
	for _, failed := range tec.Failures() {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO tool_execution_failures (evidence_id, tool, reason, degraded, provenance)
			VALUES (?, ?, ?, ?, ?)
		`, evidenceID, failed.Tool(), failed.Reason(), failed.Degraded(), failed.Provenance().String())
		if err != nil {
			return fmt.Errorf("insert tool execution failure of %s: %w", failed.Tool(), err)
		}
	}
	return nil
}

func (r *Repository) saveLicenseDependencies(ctx context.Context, transaction *database.Tx, evidenceID uuid.UUID, lc license.Content) error {
	if _, err := transaction.ExecContext(ctx, "DELETE FROM license_dependencies WHERE evidence_id = ?", evidenceID); err != nil {
		return fmt.Errorf("clear existing license dependencies: %w", err)
	}
	for _, dependency := range lc.Dependencies() {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO license_dependencies (evidence_id, name, version, license)
			VALUES (?, ?, ?, ?)
		`, evidenceID, dependency.Name(), dependency.Version(), dependency.License())
		if err != nil {
			return fmt.Errorf("insert license dependency: %w", err)
		}
	}
	return nil
}

func (r *Repository) saveRulings(ctx context.Context, transaction *database.Tx, caseFileID uuid.UUID, verdict verdict.Result) error {
	_, err := transaction.ExecContext(ctx, "DELETE FROM rulings WHERE casefile_id = ?", caseFileID)
	if err != nil {
		return fmt.Errorf("clear existing rulings: %w", err)
	}

	for position, ruling := range verdict.Rulings() {
		conditions, err := conditionsColumn(ruling.Conditions())
		if err != nil {
			return err
		}
		_, err = transaction.ExecContext(ctx, `
			INSERT INTO rulings (casefile_id, subtype, passed, detail, conditions, sort_order, state)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, caseFileID, ruling.Subtype().String(),
			database.BoolToInt(ruling.Passed()), ruling.Detail(), conditions, position, ruling.State().String())
		if err != nil {
			return fmt.Errorf("insert ruling %s: %w", ruling.Subtype(), err)
		}
	}
	return nil
}

func (r *Repository) CommitSeenAt(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, commitSHA casefilevo.CommitSHA, branch casefilevo.Branch) (time.Time, bool, error) {
	var first sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT min(commit_seen_at) FROM casefiles
		WHERE tenant_id = ? AND project_id = ? AND commit_sha = ? AND branch = ?
	`, tenantID.UUID(), projectID.UUID(), commitSHA.String(), branch.String()).Scan(&first)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("find when the commit was first seen: %w", err)
	}
	if !first.Valid {
		return time.Time{}, false, nil
	}
	seen, err := database.ParseTime(first.String)
	if err != nil {
		return time.Time{}, false, database.Unreadable("commit "+commitSHA.String()+" of project "+projectID.String(), fmt.Errorf("commit_seen_at: %w", err))
	}
	return seen, true, nil
}

func (r *Repository) FindByID(ctx context.Context, tenantScope tenant.TenantID, caseFileID casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	var found casefileagg.CaseFile
	err := database.ReadInOneView(ctx, r.db, "case file "+caseFileID.String(), func(transaction *database.Tx) error {
		var err error
		found, err = reading{transaction: transaction}.caseFile(ctx, tenantScope, caseFileID)
		return err
	})
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("read the case file: %w", err)
	}
	return found, nil
}

type reading struct {
	transaction *database.Tx
}

func scopeColumns(caseFile casefileagg.CaseFile) (any, any, error) {
	scope, known := caseFile.Scope()
	if !known {
		return nil, nil, nil
	}
	excluded := make([]string, 0, len(scope.Excludes()))
	for _, exclude := range scope.Excludes() {
		excluded = append(excluded, exclude.String())
	}
	encoded, err := json.Marshal(excluded)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal the excludes of the scope: %w", err)
	}
	return scope.Pattern().String(), string(encoded), nil
}

func notLookedAtColumn(places []standing.Origin) (any, error) {
	if len(places) == 0 {
		return nil, nil
	}
	stored := make([]originDTO, 0, len(places))
	for _, place := range places {
		source, _ := place.Source()
		file, _ := place.Place()
		stored = append(stored, originDTO{Source: source.String(), File: file})
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		return nil, fmt.Errorf("marshal what the run did not look at: %w", err)
	}
	return string(encoded), nil
}

func notLookedAtFrom(column sql.NullString) ([]standing.Origin, error) {
	if !column.Valid {
		return nil, nil
	}
	var stored []originDTO
	if err := json.Unmarshal([]byte(column.String), &stored); err != nil {
		return nil, fmt.Errorf("unmarshal what the run did not look at: %w", err)
	}
	places := make([]standing.Origin, 0, len(stored))
	for _, each := range stored {
		source, err := evidence.NewSource(each.Source)
		if err != nil {
			return nil, fmt.Errorf("source of what the run did not look at: %w", err)
		}
		places = append(places, standing.NewOrigin(source, each.File))
	}
	return places, nil
}

func scopeFrom(pattern, excludes sql.NullString) ([]casefileagg.Option, error) {
	if !pattern.Valid {
		return nil, nil
	}
	parsedPattern, err := projectvo.NewTargetPattern(pattern.String)
	if err != nil {
		return nil, fmt.Errorf("stored scope pattern: %w", err)
	}
	var excluded []string
	if excludes.Valid {
		if err := json.Unmarshal([]byte(excludes.String), &excluded); err != nil {
			return nil, fmt.Errorf("unmarshal the excludes of the scope: %w", err)
		}
	}
	parsedExcludes := make([]projectvo.TargetPattern, 0, len(excluded))
	for _, raw := range excluded {
		parsed, err := projectvo.NewTargetPattern(raw)
		if err != nil {
			return nil, fmt.Errorf("stored scope exclude: %w", err)
		}
		parsedExcludes = append(parsedExcludes, parsed)
	}
	scope, err := projectvo.NewScope(parsedPattern, parsedExcludes)
	if err != nil {
		return nil, fmt.Errorf("stored scope: %w", err)
	}
	return []casefileagg.Option{casefileagg.LookingAt(scope)}, nil
}

func (r reading) caseFile(ctx context.Context, tenantScope tenant.TenantID, caseFileID casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	var cfID, projectID, tenantID uuid.UUID
	var commitSHA, branch, startedAtStr, commitSeenAtStr string
	var verdictOutcome, verdictEvaluatedAt sql.NullString
	var isFreshEval, compared bool
	var scopePattern, scopeExcludes, notLookedAt sql.NullString
	var takesWhatWasSeen, takesCoverage bool
	var existingCount, resolvedCount, newCount, version int

	err := r.transaction.QueryRowContext(ctx, `
		SELECT id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at,
		       verdict_outcome, verdict_evaluated_at, is_fresh_evaluation, version,
		       new_findings, existing_findings, resolved_findings, compared,
		       scope_pattern, scope_excludes, baseline_takes_what_was_seen, baseline_takes_coverage, not_looked_at
		FROM casefiles WHERE id = ? AND tenant_id = ?
	`, caseFileID.UUID(), tenantScope.UUID()).Scan(&cfID, &projectID, &tenantID, &commitSHA, &branch, &startedAtStr, &commitSeenAtStr,
		&verdictOutcome, &verdictEvaluatedAt, &isFreshEval, &version,
		&newCount, &existingCount, &resolvedCount, &compared, &scopePattern, &scopeExcludes, &takesWhatWasSeen, &takesCoverage, &notLookedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return casefileagg.CaseFile{}, fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, caseFileID)
		}
		return casefileagg.CaseFile{}, fmt.Errorf("query casefile: %w", err)
	}

	startedAt, err := database.ParseTime(startedAtStr)
	if err != nil {
		return casefileagg.CaseFile{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("started_at: %w", err))
	}

	commitSeenAt, err := database.ParseTime(commitSeenAtStr)
	if err != nil {
		return casefileagg.CaseFile{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("commit_seen_at: %w", err))
	}

	evidences, err := r.loadEvidences(ctx, cfID)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("load evidences: %w", err)
	}

	var verdict *verdict.Result
	if verdictOutcome.Valid {
		v, err := r.loadVerdict(ctx, cfID, verdictOutcome.String, verdictEvaluatedAt.String)
		if err != nil {
			return casefileagg.CaseFile{}, fmt.Errorf("load verdict: %w", err)
		}
		verdict = &v
	}

	var found *changes.Changes
	if compared {
		loaded, err := r.loadChanges(ctx, cfID, newCount, existingCount, resolvedCount)
		if err != nil {
			return casefileagg.CaseFile{}, fmt.Errorf("load changes of case file %s: %w", caseFileID, err)
		}
		found = &loaded
	}

	commit, err := casefilevo.NewCommitSHA(commitSHA)
	if err != nil {
		return casefileagg.CaseFile{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("commit sha: %w", err))
	}
	branchName, err := casefilevo.NewBranch(branch)
	if err != nil {
		return casefileagg.CaseFile{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("branch: %w", err))
	}
	scannedCaseFileID := casefilevo.NewCaseFileID(cfID)
	projID := projectvo.NewProjectID(projectID)

	looked, err := scopeFrom(scopePattern, scopeExcludes)
	if err != nil {
		return casefileagg.CaseFile{}, database.Unreadable("case file "+caseFileID.String(), err)
	}
	left, err := notLookedAtFrom(notLookedAt)
	if err != nil {
		return casefileagg.CaseFile{}, database.Unreadable("case file "+caseFileID.String(), err)
	}
	looked = append(looked, casefileagg.NotLookingAt(left), casefileagg.WithWhatMayBecomeTheBaseline(takesWhatWasSeen, takesCoverage))
	reconstituted, err := casefileagg.ReconstituteCaseFile(scannedCaseFileID, tenant.NewTenantID(tenantID), projID, commit, branchName, startedAt, commitSeenAt, evidences, verdict, found, isFreshEval, version, looked...)
	if err != nil {
		return casefileagg.CaseFile{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("reconstitute: %w", err))
	}
	return reconstituted, nil
}

func (r reading) loadChanges(ctx context.Context, caseFileID uuid.UUID, newCount, existingCount, resolvedCount int) (found changes.Changes, err error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT DISTINCT fingerprint FROM findings WHERE casefile_id = ? AND status = ?
	`, caseFileID, changes.StatusNew.String())
	if err != nil {
		return changes.Changes{}, fmt.Errorf("query the new findings: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			found, err = changes.Changes{}, errors.Join(err, fmt.Errorf("close the new findings: %w", closeErr))
		}
	}()

	var fingerprints []string
	for rows.Next() {
		var fingerprint string
		if err := rows.Scan(&fingerprint); err != nil {
			return changes.Changes{}, fmt.Errorf("scan a new finding: %w", err)
		}
		fingerprints = append(fingerprints, fingerprint)
	}
	if err := rows.Err(); err != nil {
		return changes.Changes{}, fmt.Errorf("read the new findings: %w", err)
	}
	found, err = changes.New(fingerprints, existingCount, resolvedCount)
	if err != nil {
		return changes.Changes{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("changes are inconsistent: %w", err))
	}
	if found.NewCount() != newCount {
		return changes.Changes{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("changes are inconsistent: %d new findings counted, %d marked new", newCount, found.NewCount()))
	}
	return found, nil
}

func newToolFailure(tool, reason string, degraded bool) (toolexecution.Failure, error) {
	build := toolexecution.NewFailure
	if degraded {
		build = toolexecution.NewDegradedFailure
	}
	failed, err := build(tool, reason)
	if err != nil {
		return toolexecution.Failure{}, fmt.Errorf("tool failure: %w", err)
	}
	return failed, nil
}

func (r reading) loadVerdict(ctx context.Context, caseFileID uuid.UUID, outcomeStr, evaluatedAtStr string) (result verdict.Result, err error) {
	evaluatedAt, err := database.ParseTime(evaluatedAtStr)
	if err != nil {
		return verdict.Result{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("verdict evaluated_at: %w", err))
	}

	rows, err := r.transaction.QueryContext(ctx, `
		SELECT subtype, detail, conditions, state
		FROM rulings WHERE casefile_id = ? ORDER BY sort_order
	`, caseFileID)
	if err != nil {
		return verdict.Result{}, fmt.Errorf("query the rulings: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			result, err = verdict.Result{}, errors.Join(err, fmt.Errorf("close the rulings: %w", closeErr))
		}
	}()

	var rulings []verdict.Ruling
	for rows.Next() {
		var subtypeStr, detail, stateStr string
		var conditionsJSON *string
		if err := rows.Scan(&subtypeStr, &detail, &conditionsJSON, &stateStr); err != nil {
			return verdict.Result{}, fmt.Errorf("scan a ruling: %w", err)
		}
		state, err := verdict.NewState(stateStr)
		if err != nil {
			return verdict.Result{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("state of a ruling: %w", err))
		}
		subtype, err := evidence.NewSubtype(subtypeStr)
		if err != nil {
			return verdict.Result{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("subtype of a ruling: %w", err))
		}
		conditions, err := conditionsFrom(conditionsJSON)
		if err != nil {
			return verdict.Result{}, database.Unreadable("case file "+caseFileID.String(), err)
		}
		rulings = append(rulings, verdict.ReconstituteRuling(subtype, state, detail, conditions...))
	}
	if err := rows.Err(); err != nil {
		return verdict.Result{}, fmt.Errorf("read the rulings: %w", err)
	}

	result, err = verdict.ReconstituteResult(outcomeStr, rulings, evaluatedAt)
	if err != nil {
		return verdict.Result{}, database.Unreadable("case file "+caseFileID.String(), fmt.Errorf("verdict: %w", err))
	}
	return result, nil
}
