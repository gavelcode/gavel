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
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/shared/domain/failure"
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
	return inTransactionWith(ctx, r.db, nil, work)
}

func readInOneView(ctx context.Context, db *database.DB, read func(transaction *database.Tx) error) error {
	oneView := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	return inTransactionWith(ctx, db, oneView, read)
}

func inTransactionWith(ctx context.Context, db *database.DB, options *sql.TxOptions, work func(transaction *database.Tx) error) error {
	transaction, err := db.BeginTx(ctx, options)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	if err := work(transaction); err != nil {
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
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

	statuses := findingStatusesOf(caseFile)
	for _, ev := range caseFile.Evidences() {
		if err := r.saveEvidence(ctx, transaction, caseFile.ID().UUID(), caseFile.ProjectID().UUID(), statuses, ev); err != nil {
			return fmt.Errorf("save evidence %s: %w", ev.ID(), err)
		}
	}

	if verdict, ok := caseFile.Verdict(); ok {
		if err := r.saveRulings(ctx, transaction, caseFile.ID().UUID(), verdict); err != nil {
			return fmt.Errorf("save rulings: %w", err)
		}
	}

	return nil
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
	var result sql.Result
	if caseFile.Version() == 0 {
		result, err = r.insertCaseFile(ctx, transaction, caseFile, verdictOutcome, verdictEvaluatedAt, len(distinct), counts)
	} else {
		result, err = transaction.ExecContext(ctx, `
			UPDATE casefiles
			SET verdict_outcome = ?, verdict_evaluated_at = ?, total_findings = ?,
			    new_findings = ?, existing_findings = ?, resolved_findings = ?, compared = ?,
			    is_fresh_evaluation = ?, baseline_takes_what_was_seen = ?, baseline_takes_coverage = ?, version = version + 1
			WHERE id = ? AND tenant_id = ? AND version = ?
		`, verdictOutcome, verdictEvaluatedAt, len(distinct),
			counts.new, counts.existing, counts.resolved, counts.compared, caseFile.IsAbsolute(),
			caseFile.WhatWasSeenMayBecomeTheBaseline(), caseFile.CoverageMayBecomeTheBaseline(),
			caseFile.ID().UUID(), caseFile.TenantID().UUID(), caseFile.Version())
	}
	if err != nil {
		if database.IsUniqueViolation(err, "casefiles_") {
			return fmt.Errorf("%w: %s", casefileagg.ErrConcurrentUpdate, caseFile.ID())
		}
		return fmt.Errorf("write casefile: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count written casefiles: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s at version %d", casefileagg.ErrConcurrentUpdate, caseFile.ID(), caseFile.Version())
	}
	return nil
}

func (r *Repository) insertCaseFile(ctx context.Context, transaction *database.Tx, caseFile casefileagg.CaseFile, verdictOutcome, verdictEvaluatedAt any, total int, counts changeCounts) (sql.Result, error) {
	pattern, excludes, err := scopeColumns(caseFile)
	if err != nil {
		return nil, err
	}
	result, err := transaction.ExecContext(ctx, `
		INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at,
		                       verdict_outcome, verdict_evaluated_at,
		                       total_findings, new_findings, existing_findings, resolved_findings, compared,
		                       is_fresh_evaluation, scope_pattern, scope_excludes,
		                       baseline_takes_what_was_seen, baseline_takes_coverage, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
	`, caseFile.ID().UUID(), caseFile.ProjectID().UUID(), caseFile.TenantID().UUID(), caseFile.CommitSHA().String(), caseFile.Branch().String(),
		caseFile.StartedAt().UTC().Format(time.RFC3339), caseFile.CommitSeenAt().UTC().Format(time.RFC3339),
		verdictOutcome, verdictEvaluatedAt,
		total, counts.new, counts.existing, counts.resolved, counts.compared,
		caseFile.IsAbsolute(), pattern, excludes,
		caseFile.WhatWasSeenMayBecomeTheBaseline(), caseFile.CoverageMayBecomeTheBaseline())
	if err != nil {
		return nil, fmt.Errorf("insert casefile: %w", err)
	}
	return result, nil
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
	found    changes.Changes
	compared bool
}

func findingStatusesOf(caseFile casefileagg.CaseFile) findingStatuses {
	found, compared := caseFile.Changes()
	return findingStatuses{found: found, compared: compared}
}

func (statuses findingStatuses) of(fingerprint string) string {
	if !statuses.compared {
		return "not_compared"
	}
	if statuses.found.IsNew(fingerprint) {
		return "new"
	}
	return "existing"
}

func (r *Repository) ReplaceEarlierRuns(ctx context.Context, judged casefileagg.CaseFile) error {
	if _, isJudged := judged.Verdict(); !isJudged {
		return fmt.Errorf("%w: only a judged run replaces the earlier ones", casefileagg.ErrNotJudged)
	}
	return r.inTransaction(ctx, func(transaction *database.Tx) error {
		var stored int
		if err := transaction.QueryRowContext(ctx, `
			SELECT count(*) FROM casefiles WHERE id = ? AND tenant_id = ? AND verdict_outcome IS NOT NULL
		`, judged.ID().UUID(), judged.TenantID().UUID()).Scan(&stored); err != nil {
			return fmt.Errorf("find the judged run: %w", err)
		}
		if stored == 0 {
			return fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, judged.ID())
		}
		_, err := transaction.ExecContext(ctx, `
			DELETE FROM casefiles c
			USING casefiles kept
			WHERE kept.id = ?
			  AND c.tenant_id = kept.tenant_id AND c.project_id = kept.project_id
			  AND c.commit_sha = kept.commit_sha AND c.branch = kept.branch
			  AND c.id <> kept.id
			  AND c.is_fresh_evaluation = kept.is_fresh_evaluation
			  AND c.verdict_outcome IS NOT NULL
			  AND (c.started_at, c.created_at, c.id) < (kept.started_at, kept.created_at, kept.id)
		`, judged.ID().UUID())
		if err != nil {
			return fmt.Errorf("delete the earlier judged runs: %w", err)
		}
		return nil
	})
}

const storedTimeLayout = "2006-01-02T15:04:05Z"

func (r *Repository) DeleteAbandonedRuns(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, deadline casefilevo.AbandonmentDeadline) error {
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM casefiles
		WHERE tenant_id = ? AND project_id = ?
		  AND verdict_outcome IS NULL
		  AND created_at <= ?
	`, tenantID.UUID(), projectID.UUID(), deadline.OpenedUntil().UTC().Format(storedTimeLayout))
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
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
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
			fin.FilePath(), fin.Line(), fin.Message(), fin.ID().Value(), statuses.of(fin.ID().Value()), fin.Provenance().String())
		if err != nil {
			return err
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
		return err
	}

	if _, err := transaction.ExecContext(ctx, "DELETE FROM coverage_by_language WHERE evidence_id = ?", evidenceID); err != nil {
		return fmt.Errorf("clear existing coverage by language: %w", err)
	}
	for _, lc := range covContent.ByLanguage() {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO coverage_by_language (evidence_id, language, total_lines, covered_lines)
			VALUES (?, ?, ?, ?)
		`, evidenceID, lc.Language().String(), lc.TotalLines(), lc.CoveredLines())
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) saveNewCodeCoverage(ctx context.Context, transaction *database.Tx, evidenceID uuid.UUID, ncc coverage.PatchContent) error {
	unmeasured, err := fileListColumn(ncc.UnmeasuredFiles())
	if err != nil {
		return err
	}
	_, err = transaction.ExecContext(ctx, `
		INSERT INTO new_code_coverage_data (evidence_id, covered_lines, coverable_lines, unmeasured_files)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(evidence_id) DO NOTHING
	`, evidenceID, ncc.CoveredLines(), ncc.CoverableLines(), unmeasured)
	return err
}

func (r *Repository) saveArchViolations(ctx context.Context, transaction *database.Tx, evidenceID uuid.UUID, ac architecture.Content) error {
	if _, err := transaction.ExecContext(ctx, "DELETE FROM architecture_violations WHERE evidence_id = ?", evidenceID); err != nil {
		return fmt.Errorf("clear existing violations: %w", err)
	}
	for _, v := range ac.Violations() {
		_, err := transaction.ExecContext(ctx, `
			INSERT INTO architecture_violations (evidence_id, rule, source_pkg, target_pkg, source_layer, target_layer, message)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, evidenceID, v.Rule(), v.SourcePkg(), v.TargetPkg(), v.Layers().Source(), v.Layers().Target(), v.Message())
		if err != nil {
			return err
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
			return err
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
		return err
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
			return err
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
		return time.Time{}, false, fmt.Errorf("parse commit_seen_at: %w", err)
	}
	return seen, true, nil
}

func (r *Repository) FindByID(ctx context.Context, tenantScope tenant.TenantID, caseFileID casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	var found casefileagg.CaseFile
	err := readInOneView(ctx, r.db, func(transaction *database.Tx) error {
		var err error
		found, err = reading{transaction: transaction}.caseFile(ctx, tenantScope, caseFileID)
		return err
	})
	if err != nil {
		return casefileagg.CaseFile{}, err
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
	var scopePattern, scopeExcludes sql.NullString
	var takesWhatWasSeen, takesCoverage bool
	var existingCount, resolvedCount, newCount, version int

	err := r.transaction.QueryRowContext(ctx, `
		SELECT id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at,
		       verdict_outcome, verdict_evaluated_at, is_fresh_evaluation, version,
		       new_findings, existing_findings, resolved_findings, compared,
		       scope_pattern, scope_excludes, baseline_takes_what_was_seen, baseline_takes_coverage
		FROM casefiles WHERE id = ? AND tenant_id = ?
	`, caseFileID.UUID(), tenantScope.UUID()).Scan(&cfID, &projectID, &tenantID, &commitSHA, &branch, &startedAtStr, &commitSeenAtStr,
		&verdictOutcome, &verdictEvaluatedAt, &isFreshEval, &version,
		&newCount, &existingCount, &resolvedCount, &compared, &scopePattern, &scopeExcludes, &takesWhatWasSeen, &takesCoverage)
	if err != nil {
		if err == sql.ErrNoRows {
			return casefileagg.CaseFile{}, fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, caseFileID)
		}
		return casefileagg.CaseFile{}, fmt.Errorf("query casefile: %w", err)
	}

	startedAt, err := database.ParseTime(startedAtStr)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("parse started_at: %w", err)
	}

	commitSeenAt, err := database.ParseTime(commitSeenAtStr)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("parse commit_seen_at: %w", err)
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
		return casefileagg.CaseFile{}, fmt.Errorf("stored commit sha of case file %s: %w", caseFileID, err)
	}
	branchName, err := casefilevo.NewBranch(branch)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("stored branch of case file %s: %w", caseFileID, err)
	}
	scannedCaseFileID := casefilevo.NewCaseFileID(cfID)
	projID := projectvo.NewProjectID(projectID)

	looked, err := scopeFrom(scopePattern, scopeExcludes)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("case file %s: %w", caseFileID, err)
	}
	looked = append(looked, casefileagg.WithWhatMayBecomeTheBaseline(takesWhatWasSeen, takesCoverage))
	reconstituted, err := casefileagg.ReconstituteCaseFile(scannedCaseFileID, tenant.NewTenantID(tenantID), projID, commit, branchName, startedAt, commitSeenAt, evidences, verdict, found, isFreshEval, version, looked...)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("reconstitute case file: %w", err)
	}
	return reconstituted, nil
}

func (r reading) loadChanges(ctx context.Context, caseFileID uuid.UUID, newCount, existingCount, resolvedCount int) (changes.Changes, error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT DISTINCT fingerprint FROM findings WHERE casefile_id = ? AND status = 'new'
	`, caseFileID)
	if err != nil {
		return changes.Changes{}, fmt.Errorf("query the new findings: %w", err)
	}
	defer func() { _ = rows.Close() }()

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
	found, err := changes.New(fingerprints, existingCount, resolvedCount)
	if err != nil {
		return changes.Changes{}, fmt.Errorf("changes stored for the case file are inconsistent: %w", err)
	}
	if found.NewCount() != newCount {
		return changes.Changes{}, fmt.Errorf("changes stored for the case file are inconsistent: %d new findings counted, %d marked new", newCount, found.NewCount())
	}
	return found, nil
}

func (r reading) loadEvidences(ctx context.Context, caseFileID uuid.UUID) ([]casefileagg.Evidence, error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT id, subtype, source, collected_at
		FROM evidences WHERE casefile_id = ?
		ORDER BY collected_at, id
	`, caseFileID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	type row struct {
		id                           uuid.UUID
		subtype, source, collectedAt string
	}
	var scanned []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.subtype, &r.source, &r.collectedAt); err != nil {
			return nil, err
		}
		scanned = append(scanned, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var evidences []casefileagg.Evidence
	for _, s := range scanned {
		ev, err := r.reconstituteEvidence(ctx, s.id, s.subtype, s.source, s.collectedAt)
		if err != nil {
			return nil, err
		}
		if ev != nil {
			evidences = append(evidences, *ev)
		}
	}
	return evidences, nil
}

func (r reading) reconstituteEvidence(ctx context.Context, idVal uuid.UUID, subtypeStr, source, collectedAtStr string) (*casefileagg.Evidence, error) {
	evID := casefileagg.NewEvidenceID(idVal)
	subtype, err := evidence.NewSubtype(subtypeStr)
	if err != nil {
		return nil, err
	}
	collectedAt, err := database.ParseTime(collectedAtStr)
	if err != nil {
		return nil, err
	}

	content, err := r.loadEvidenceContent(ctx, idVal, subtype)
	if err != nil {
		return nil, fmt.Errorf("load content for evidence %s: %w", idVal, err)
	}
	if content == nil {
		return nil, nil
	}

	named, err := evidence.NewSource(source)
	if err != nil {
		return nil, fmt.Errorf("evidence %s source: %w", idVal, err)
	}
	ev, err := casefileagg.ReconstituteEvidence(evID, subtype, named, content, collectedAt)
	if err != nil {
		return nil, fmt.Errorf("reconstitute evidence %s: %w", idVal, err)
	}
	return &ev, nil
}

func (r reading) loadEvidenceContent(ctx context.Context, evidenceID uuid.UUID, subtype evidence.Subtype) (evidence.Content, error) {
	if subtype.IsFindingBased() {
		return r.loadFindingsContent(ctx, evidenceID, subtype)
	}
	switch subtype {
	case evidence.SubtypeCoverage:
		return r.loadCoverageContent(ctx, evidenceID)
	case evidence.SubtypeNewCodeCoverage:
		return r.loadNewCodeCoverageContent(ctx, evidenceID)
	case evidence.SubtypeArchitecture:
		return r.loadArchitectureContent(ctx, evidenceID)
	case evidence.SubtypeToolExecution:
		return r.loadToolExecutionContent(ctx, evidenceID)
	case evidence.SubtypeLicense:
		return r.loadLicenseContent(ctx, evidenceID)
	}
	return nil, fmt.Errorf("%w: subtype %s", errUnsupportedContent, subtype)
}

func (r reading) loadFindingsContent(ctx context.Context, evidenceID uuid.UUID, subtype evidence.Subtype) (evidence.Content, error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT tool, rule_id, severity, file_path, line, message, fingerprint, provenance
		FROM findings WHERE evidence_id = ?
		ORDER BY id
	`, evidenceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var findings []finding.Finding
	for rows.Next() {
		var tool, ruleID, severityStr, filePath, message, fpStr, provenanceStr string
		var line int
		if err := rows.Scan(&tool, &ruleID, &severityStr, &filePath, &line, &message, &fpStr, &provenanceStr); err != nil {
			return nil, err
		}
		provenance, err := evidence.NewProvenance(provenanceStr)
		if err != nil {
			return nil, err
		}
		severity, err := finding.NewSeverity(severityStr)
		if err != nil {
			return nil, err
		}
		fp, err := finding.NewFingerprintID(fpStr)
		if err != nil {
			return nil, err
		}
		f, err := finding.NewFinding(tool, ruleID, severity, filePath, line, message, fp)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f.WithProvenance(provenance))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return finding.NewContent(subtype, findings)
}

func (r reading) loadCoverageContent(ctx context.Context, evidenceID uuid.UUID) (evidence.Content, error) {
	var totalLines, coveredLines int
	var untestedColumn *string
	err := r.transaction.QueryRowContext(ctx, `
		SELECT total_lines, covered_lines, untested_files FROM coverage_data WHERE evidence_id = ?
	`, evidenceID).Scan(&totalLines, &coveredLines, &untestedColumn)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	untested, err := fileListFrom(untestedColumn)
	if err != nil {
		return nil, err
	}

	langRows, err := r.transaction.QueryContext(ctx, `
		SELECT language, total_lines, covered_lines
		FROM coverage_by_language WHERE evidence_id = ?
		ORDER BY id
	`, evidenceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = langRows.Close() }()

	var byLanguage []coverage.LanguageStats
	for langRows.Next() {
		var langStr string
		var langTotal, langCovered int
		if err := langRows.Scan(&langStr, &langTotal, &langCovered); err != nil {
			return nil, err
		}
		lang, err := language.NewLanguage(langStr)
		if err != nil {
			return nil, err
		}
		lCov, err := coverage.NewLanguageStats(lang, langTotal, langCovered)
		if err != nil {
			return nil, err
		}
		byLanguage = append(byLanguage, lCov)
	}
	if err := langRows.Err(); err != nil {
		return nil, err
	}

	content, err := coverage.NewContent(totalLines, coveredLines, byLanguage, coverage.Untested(untested...))
	if err != nil {
		return nil, fmt.Errorf("coverage content: %w", err)
	}
	return content, nil
}

func (r reading) loadNewCodeCoverageContent(ctx context.Context, evidenceID uuid.UUID) (evidence.Content, error) {
	var coveredLines, coverableLines int
	var unmeasured *string
	err := r.transaction.QueryRowContext(ctx, `
		SELECT covered_lines, coverable_lines, unmeasured_files FROM new_code_coverage_data WHERE evidence_id = ?
	`, evidenceID).Scan(&coveredLines, &coverableLines, &unmeasured)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("load new code coverage: %w", err)
	}
	files, err := fileListFrom(unmeasured)
	if err != nil {
		return nil, err
	}
	content, err := coverage.NewPatchContent(coveredLines, coverableLines, coverage.NotMeasured(files...))
	if err != nil {
		return nil, fmt.Errorf("new code coverage evidence: %w", err)
	}
	return content, nil
}

func (r reading) loadArchitectureContent(ctx context.Context, evidenceID uuid.UUID) (evidence.Content, error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT rule, source_pkg, target_pkg, source_layer, target_layer, message
		FROM architecture_violations WHERE evidence_id = ?
		ORDER BY id
	`, evidenceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var violations []architecture.Violation
	for rows.Next() {
		var rule, sourcePkg, targetPkg, sourceLayer, targetLayer, message string
		if err := rows.Scan(&rule, &sourcePkg, &targetPkg, &sourceLayer, &targetLayer, &message); err != nil {
			return nil, err
		}
		v, err := architecture.NewViolation(rule, sourcePkg, targetPkg, message, architecture.BetweenLayers(sourceLayer, targetLayer))
		if err != nil {
			return nil, err
		}
		violations = append(violations, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return architecture.NewContent(violations)
}

func (r reading) loadToolExecutionContent(ctx context.Context, evidenceID uuid.UUID) (evidence.Content, error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT tool, reason, degraded, provenance
		FROM tool_execution_failures WHERE evidence_id = ?
		ORDER BY id
	`, evidenceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var failures []toolexecution.Failure
	for rows.Next() {
		var tool, reason, provenanceStr string
		var degraded bool
		if err := rows.Scan(&tool, &reason, &degraded, &provenanceStr); err != nil {
			return nil, err
		}
		provenance, err := evidence.NewProvenance(provenanceStr)
		if err != nil {
			return nil, err
		}
		failed, err := newToolFailure(tool, reason, degraded)
		if err != nil {
			return nil, err
		}
		failures = append(failures, failed.WithProvenance(provenance))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return toolexecution.NewContent(failures)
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

func (r reading) loadLicenseContent(ctx context.Context, evidenceID uuid.UUID) (evidence.Content, error) {
	rows, err := r.transaction.QueryContext(ctx, `
		SELECT name, version, license
		FROM license_dependencies WHERE evidence_id = ?
		ORDER BY id
	`, evidenceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var dependencies []license.Dependency
	for rows.Next() {
		var name, version, licenseName string
		if err := rows.Scan(&name, &version, &licenseName); err != nil {
			return nil, err
		}
		dependency, err := license.NewDependency(name, version, licenseName)
		if err != nil {
			return nil, err
		}
		dependencies = append(dependencies, dependency)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	content, err := license.NewContent(dependencies)
	if err != nil {
		return nil, fmt.Errorf("license content: %w", err)
	}
	return content, nil
}

func (r reading) loadVerdict(ctx context.Context, caseFileID uuid.UUID, outcomeStr, evaluatedAtStr string) (verdict.Result, error) {
	evaluatedAt, err := database.ParseTime(evaluatedAtStr)
	if err != nil {
		return verdict.Result{}, fmt.Errorf("parse verdict evaluated_at: %w", err)
	}

	rows, err := r.transaction.QueryContext(ctx, `
		SELECT subtype, detail, conditions, state
		FROM rulings WHERE casefile_id = ? ORDER BY sort_order
	`, caseFileID)
	if err != nil {
		return verdict.Result{}, err
	}
	defer func() { _ = rows.Close() }()

	var rulings []verdict.Ruling
	for rows.Next() {
		var subtypeStr, detail, stateStr string
		var conditionsJSON *string
		if err := rows.Scan(&subtypeStr, &detail, &conditionsJSON, &stateStr); err != nil {
			return verdict.Result{}, err
		}
		state, err := verdict.NewState(stateStr)
		if err != nil {
			return verdict.Result{}, fmt.Errorf("read the state of a ruling: %w", err)
		}
		subtype, err := evidence.NewSubtype(subtypeStr)
		if err != nil {
			return verdict.Result{}, err
		}
		conditions, err := conditionsFrom(conditionsJSON)
		if err != nil {
			return verdict.Result{}, err
		}
		rulings = append(rulings, verdict.ReconstituteRuling(subtype, state, detail, conditions...))
	}
	if err := rows.Err(); err != nil {
		return verdict.Result{}, err
	}

	return verdict.ReconstituteResult(outcomeStr, rulings, evaluatedAt)
}
