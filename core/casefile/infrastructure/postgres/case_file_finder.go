package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/casefile/application/runscope"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/percent"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type CaseFileFinder struct {
	db *database.DB
}

func NewCaseFileFinder(db *database.DB) *CaseFileFinder {
	return &CaseFileFinder{db: db}
}

func (q *CaseFileFinder) List(ctx context.Context, tenantID tenant.TenantID, filters casefilelist.Filters, limit, offset int) ([]casefilelist.CaseFileSummary, int, error) {
	var items []casefilelist.CaseFileSummary
	var total int
	err := database.ReadInOneView(ctx, q.db, "the case file list", func(transaction *database.Tx) error {
		var err error
		items, total, err = listCaseFilesIn(ctx, transaction, tenantID, filters, limit, offset)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list case files: %w", err)
	}
	return items, total, nil
}

func listCaseFilesIn(ctx context.Context, transaction *database.Tx, tenantID tenant.TenantID, filters casefilelist.Filters, limit, offset int) (items []casefilelist.CaseFileSummary, total int, err error) {
	where, args := buildCaseFileFilter(tenantID, filters)

	if err := transaction.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM casefiles c"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count casefiles: %w", err)
	}

	rows, err := transaction.QueryContext(ctx, `
		SELECT c.id, c.project_id, c.commit_sha, c.branch, c.started_at,
		       c.verdict_outcome, c.total_findings, c.new_findings, c.existing_findings,
		       c.resolved_findings,
		       c.covered_lines, c.total_lines,
		       c.created_at, c.is_fresh_evaluation, c.scope_pattern, c.scope_excludes,
		       EXISTS (SELECT 1 FROM rulings r WHERE r.casefile_id = c.id AND r.state = ?),
		       `+rulingSubtypesOf("c")+`
		FROM casefiles c
		`+where+`
		ORDER BY `+listOrder(filters)+`
		LIMIT ? OFFSET ?
	`, append(append([]any{verdict.StateIncomplete.String()}, args...), limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list case files: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			items, total, err = nil, 0, errors.Join(err, fmt.Errorf("close the case file list: %w", closeErr))
		}
	}()

	for rows.Next() {
		summary, err := scanCaseFileSummary(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read the case file list: %w", err)
	}
	return items, total, nil
}

func listOrder(filters casefilelist.Filters) string {
	if filters.Branch.IsZero() {
		return newestRunFirst("c")
	}
	return newestSeenCommitFirst("c")
}

func buildCaseFileFilter(tenantID tenant.TenantID, filters casefilelist.Filters) (where string, args []any) {
	conditions := []string{"c.tenant_id = ?"}
	args = []any{tenantID.UUID()}
	if len(filters.InProjects) > 0 {
		conditions = append(conditions, "c.project_id IN ("+placeholders(len(filters.InProjects))+")")
		for _, id := range filters.InProjects {
			args = append(args, id.String())
		}
	}
	if !filters.ProjectID.IsZero() {
		conditions = append(conditions, "c.project_id = ?")
		args = append(args, filters.ProjectID.String())
	}
	if !filters.Branch.IsZero() {
		conditions = append(conditions, "c.branch = ?")
		args = append(args, filters.Branch.String())
	}
	if filters.OnlyState {
		conditions = append(conditions, runThatIsTheStateOfTheProject)
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func (q *CaseFileFinder) GetByID(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID) (*casefileget.CaseFileDetail, error) {
	var found *casefileget.CaseFileDetail
	err := database.ReadInOneView(ctx, q.db, "case file "+caseFileID.String(), func(transaction *database.Tx) error {
		var err error
		found, err = getCaseFileIn(ctx, transaction, tenantID, caseFileID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read case file %s: %w", caseFileID, err)
	}
	return found, nil
}

func getCaseFileIn(ctx context.Context, transaction *database.Tx, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID) (*casefileget.CaseFileDetail, error) {
	var detail casefileget.CaseFileDetail
	var verdictOutcome sql.NullString
	var coveredLines, totalLines, totalFindings sql.NullInt64
	var startedAtStr, createdAtStr string
	var scopePattern, scopeExcludes sql.NullString
	var rulingSubtypes string

	err := transaction.QueryRowContext(ctx, `
		SELECT c.id, c.project_id, c.commit_sha, c.branch, c.started_at,
		       c.verdict_outcome, c.total_findings, c.new_findings, c.existing_findings,
		       c.resolved_findings,
		       c.covered_lines, c.total_lines,
		       c.created_at, c.is_fresh_evaluation, c.scope_pattern, c.scope_excludes,
		       EXISTS (SELECT 1 FROM rulings r WHERE r.casefile_id = c.id AND r.state = ?),
		       `+rulingSubtypesOf("c")+`
		FROM casefiles c
		WHERE c.id = ? AND c.tenant_id = ?
	`, verdict.StateIncomplete.String(), caseFileID.String(), tenantID.UUID()).Scan(&detail.ID, &detail.ProjectID, &detail.CommitSHA, &detail.Branch, &startedAtStr,
		&verdictOutcome, &totalFindings, &detail.NewFindings, &detail.ExistingFindings,
		&detail.ResolvedFindings, &coveredLines, &totalLines, &createdAtStr, &detail.Absolute, &scopePattern, &scopeExcludes, &detail.Incomplete, &rulingSubtypes)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, caseFileID)
		}
		return nil, fmt.Errorf("query case file %s: %w", caseFileID, err)
	}

	detail.VerdictOutcome = verdictOutcome.String
	detail.JudgedByGate, err = judgedByGate(rulingSubtypes)
	if err != nil {
		return nil, err
	}
	detail.TotalFindings = findingsCountOf(totalFindings)
	detail.Scope, err = scopeViewOf(scopePattern, scopeExcludes)
	if err != nil {
		return nil, database.Unreadable("case file "+detail.ID, fmt.Errorf("scope: %w", err))
	}
	detail.CoveragePercent = coveragePercentOf(coveredLines, totalLines)
	detail.StartedAt, err = database.ParseTime(startedAtStr)
	if err != nil {
		return nil, database.Unreadable("case file "+detail.ID, fmt.Errorf("started_at: %w", err))
	}
	detail.CreatedAt, err = database.ParseTime(createdAtStr)
	if err != nil {
		return nil, database.Unreadable("case file "+detail.ID, fmt.Errorf("created_at: %w", err))
	}

	evidences, err := loadEvidenceSummaries(ctx, transaction, caseFileID.String())
	if err != nil {
		return nil, err
	}
	detail.Evidences = evidences

	rulings, err := loadRulingViews(ctx, transaction, caseFileID.String())
	if err != nil {
		return nil, err
	}
	detail.Rulings = rulings

	return &detail, nil
}

func loadEvidenceSummaries(ctx context.Context, transaction *database.Tx, caseFileID string) (items []casefileget.EvidenceSummary, err error) {
	rows, err := transaction.QueryContext(ctx, `
		SELECT id, subtype, source, collected_at
		FROM evidences WHERE casefile_id = ?
		ORDER BY collected_at, id
	`, caseFileID)
	if err != nil {
		return nil, fmt.Errorf("query the evidences of case file %s: %w", caseFileID, err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			items, err = nil, errors.Join(err, fmt.Errorf("close the evidences of case file %s: %w", caseFileID, closeErr))
		}
	}()

	for rows.Next() {
		var summary casefileget.EvidenceSummary
		var collectedAtStr string
		if err := rows.Scan(&summary.ID, &summary.Subtype, &summary.Source, &collectedAtStr); err != nil {
			return nil, fmt.Errorf("scan an evidence of case file %s: %w", caseFileID, err)
		}
		summary.CollectedAt, err = database.ParseTime(collectedAtStr)
		if err != nil {
			return nil, database.Unreadable("evidence "+summary.ID, fmt.Errorf("collected_at: %w", err))
		}
		items = append(items, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the evidences of case file %s: %w", caseFileID, err)
	}
	return items, nil
}

func loadRulingViews(ctx context.Context, transaction *database.Tx, caseFileID string) (items []casefileget.RulingView, err error) {
	rows, err := transaction.QueryContext(ctx, `
		SELECT subtype, passed, detail, state, conditions
		FROM rulings WHERE casefile_id = ? ORDER BY sort_order
	`, caseFileID)
	if err != nil {
		return nil, fmt.Errorf("query the rulings of case file %s: %w", caseFileID, err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			items, err = nil, errors.Join(err, fmt.Errorf("close the rulings of case file %s: %w", caseFileID, closeErr))
		}
	}()

	for rows.Next() {
		var ruling casefileget.RulingView
		var passedInt int
		var conditions *string
		if err := rows.Scan(&ruling.Subtype, &passedInt, &ruling.Detail, &ruling.State, &conditions); err != nil {
			return nil, fmt.Errorf("scan a ruling: %w", err)
		}
		ruling.Passed = passedInt != 0
		ruling.Conditions, err = conditionViewsFrom(conditions)
		if err != nil {
			return nil, database.Unreadable("case file "+caseFileID, fmt.Errorf("conditions of the ruling %s: %w", ruling.Subtype, err))
		}
		items = append(items, ruling)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the rulings of case file %s: %w", caseFileID, err)
	}
	return items, nil
}

func scanCaseFileSummary(rows *sql.Rows) (casefilelist.CaseFileSummary, error) {
	var summary casefilelist.CaseFileSummary
	var verdictOutcome sql.NullString
	var coveredLines, totalLines, totalFindings sql.NullInt64
	var startedAtStr, createdAtStr string
	var scopePattern, scopeExcludes sql.NullString
	var rulingSubtypes string

	err := rows.Scan(&summary.ID, &summary.ProjectID, &summary.CommitSHA, &summary.Branch, &startedAtStr,
		&verdictOutcome, &totalFindings, &summary.NewFindings, &summary.ExistingFindings,
		&summary.ResolvedFindings, &coveredLines, &totalLines, &createdAtStr, &summary.Absolute, &scopePattern, &scopeExcludes, &summary.Incomplete, &rulingSubtypes)
	if err != nil {
		return casefilelist.CaseFileSummary{}, fmt.Errorf("scan a case file: %w", err)
	}

	summary.VerdictOutcome = verdictOutcome.String
	summary.JudgedByGate, err = judgedByGate(rulingSubtypes)
	if err != nil {
		return casefilelist.CaseFileSummary{}, err
	}
	summary.TotalFindings = findingsCountOf(totalFindings)
	summary.Scope, err = scopeViewOf(scopePattern, scopeExcludes)
	if err != nil {
		return casefilelist.CaseFileSummary{}, database.Unreadable("case file "+summary.ID, fmt.Errorf("scope: %w", err))
	}
	summary.CoveragePercent = coveragePercentOf(coveredLines, totalLines)
	summary.StartedAt, err = database.ParseTime(startedAtStr)
	if err != nil {
		return casefilelist.CaseFileSummary{}, database.Unreadable("case file "+summary.ID, fmt.Errorf("started_at: %w", err))
	}
	summary.CreatedAt, err = database.ParseTime(createdAtStr)
	if err != nil {
		return casefilelist.CaseFileSummary{}, database.Unreadable("case file "+summary.ID, fmt.Errorf("created_at: %w", err))
	}

	return summary, nil
}

func coveragePercentOf(coveredLines, totalLines sql.NullInt64) *float64 {
	if !totalLines.Valid || totalLines.Int64 <= 0 {
		return nil
	}
	measured := percent.Of(int(coveredLines.Int64), int(totalLines.Int64)).Float()
	return &measured
}

func scopeViewOf(pattern, excludes sql.NullString) (*runscope.Scope, error) {
	if !pattern.Valid {
		return nil, nil
	}
	listed := []string{}
	if excludes.Valid {
		if err := json.Unmarshal([]byte(excludes.String), &listed); err != nil {
			return nil, fmt.Errorf("read the excludes: %w", err)
		}
	}
	return &runscope.Scope{Pattern: pattern.String, Excludes: listed}, nil
}

func findingsCountOf(stored sql.NullInt64) *int {
	if !stored.Valid {
		return nil
	}
	count := int(stored.Int64)
	return &count
}
