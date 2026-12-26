package postgres

import (
	"context"
	"fmt"
	"strings"

	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

const worstReportOfEachFingerprint = `f.id = (
	SELECT first.id FROM findings first
	WHERE first.casefile_id = f.casefile_id AND first.fingerprint = f.fingerprint
	ORDER BY CASE first.severity WHEN 'error' THEN 3 WHEN 'warning' THEN 2 WHEN 'note' THEN 1 ELSE 0 END DESC, first.id
	LIMIT 1
)`

type FindingFinder struct {
	db *database.DB
}

func NewFindingFinder(db *database.DB) *FindingFinder {
	return &FindingFinder{db: db}
}

func (q *FindingFinder) List(ctx context.Context, tenantID tenant.TenantID, filters findinglist.Filters, limit, offset int) ([]findinglist.FindingView, int, error) {
	if filters.CaseFileID.IsZero() && len(filters.Followed) == 0 {
		return nil, 0, nil
	}
	var items []findinglist.FindingView
	var total int
	err := readInOneView(ctx, q.db, func(transaction *database.Tx) error {
		var err error
		items, total, err = listFindingsIn(ctx, transaction, tenantID, filters, limit, offset)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func listFindingsIn(ctx context.Context, transaction *database.Tx, tenantID tenant.TenantID, filters findinglist.Filters, limit, offset int) ([]findinglist.FindingView, int, error) {
	where, args := buildFindingWhere(tenantID, filters)
	var total int
	countQuery := "SELECT COUNT(*) FROM findings f" + where
	if err := transaction.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count findings: %w", err)
	}

	dataQuery := `
		SELECT f.tool, f.rule_id, f.severity, f.file_path, f.line,
		       f.message, f.fingerprint, f.status,
		       COALESCE(e.source, '') as source,
		       COALESCE(cf.commit_sha, '') as commit_sha,
		       COALESCE(cf.project_id::text, '') as project_id,
		       COALESCE(f.casefile_id::text, '') as casefile_id
		FROM findings f
		LEFT JOIN evidences e ON f.evidence_id = e.id
		LEFT JOIN casefiles cf ON cf.id = f.casefile_id` + where + `
		ORDER BY f.created_at DESC, f.id
		LIMIT ? OFFSET ?`
	dataArgs := append(args, limit, offset)

	rows, err := transaction.QueryContext(ctx, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	var items []findinglist.FindingView
	for rows.Next() {
		var findingView findinglist.FindingView
		if err := rows.Scan(&findingView.Tool, &findingView.RuleID, &findingView.Severity, &findingView.FilePath,
			&findingView.Line, &findingView.Message, &findingView.FingerprintID, &findingView.Status, &findingView.Source,
			&findingView.CommitSHA, &findingView.ProjectID, &findingView.CaseFileID); err != nil {
			return nil, 0, err
		}
		items = append(items, findingView)
	}
	return items, total, rows.Err()
}

func (q *FindingFinder) ListByFile(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, filePath string) ([]findinglist.FindingView, error) {
	rows, err := q.db.QueryContext(ctx, `
		SELECT f.tool, f.rule_id, f.severity, f.file_path, f.line,
		       f.message, f.fingerprint, f.status,
		       COALESCE(e.source, '') as source,
		       COALESCE(cf.commit_sha, '') as commit_sha,
		       COALESCE(cf.project_id::text, '') as project_id,
		       COALESCE(f.casefile_id::text, '') as casefile_id
		FROM findings f
		LEFT JOIN evidences e ON f.evidence_id = e.id
		LEFT JOIN casefiles cf ON cf.id = f.casefile_id
		WHERE f.casefile_id = ? AND f.file_path = ? AND cf.tenant_id = ?
		  AND `+worstReportOfEachFingerprint+`
		ORDER BY f.line ASC, f.id
	`, caseFileID.String(), filePath, tenantID.String())
	if err != nil {
		return nil, fmt.Errorf("list findings by file: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []findinglist.FindingView
	for rows.Next() {
		var findingView findinglist.FindingView
		if err := rows.Scan(&findingView.Tool, &findingView.RuleID, &findingView.Severity, &findingView.FilePath,
			&findingView.Line, &findingView.Message, &findingView.FingerprintID, &findingView.Status, &findingView.Source,
			&findingView.CommitSHA, &findingView.ProjectID, &findingView.CaseFileID); err != nil {
			return nil, err
		}
		items = append(items, findingView)
	}
	return items, rows.Err()
}

func latestRunsOf(tenantID tenant.TenantID, followed []findinglist.ProjectBranch) (string, []any) {
	args := make([]any, 0, 1+2*len(followed))
	args = append(args, tenantID.UUID())
	pairs := make([]string, 0, len(followed))
	for _, pair := range followed {
		pairs = append(pairs, "(c.project_id = ? AND c.branch = ?)")
		args = append(args, pair.ProjectID.String(), pair.Branch.String())
	}
	query := `SELECT latest.id FROM (
		SELECT c.id, ROW_NUMBER() OVER (
		           PARTITION BY c.project_id
		           ORDER BY c.commit_seen_at DESC, c.started_at DESC, c.created_at DESC, c.id
		       ) AS recency
		FROM casefiles c
		WHERE c.tenant_id = ? AND ` + runThatIsTheStateOfTheProject + ` AND (` + strings.Join(pairs, " OR ") + `)
	) latest WHERE latest.recency = 1`
	return query, args
}

func buildFindingWhere(tenantID tenant.TenantID, filters findinglist.Filters) (string, []any) {
	conditions := []string{"f.casefile_id IN (SELECT id FROM casefiles WHERE tenant_id = ?)", worstReportOfEachFingerprint}
	args := []any{tenantID.UUID()}

	if !filters.ProjectID.IsZero() {
		conditions = append(conditions, "f.project_id = ?")
		args = append(args, filters.ProjectID.String())
	}
	if len(filters.ProjectIDs) > 0 {
		conditions = append(conditions, "f.project_id IN ("+placeholders(len(filters.ProjectIDs))+")")
		for _, id := range filters.ProjectIDs {
			args = append(args, id.String())
		}
	}
	if !filters.CaseFileID.IsZero() {
		conditions = append(conditions, "f.casefile_id = ?")
		args = append(args, filters.CaseFileID.String())
	} else {
		latestRuns, latestArgs := latestRunsOf(tenantID, filters.Followed)
		conditions = append(conditions, "f.casefile_id IN ("+latestRuns+")")
		args = append(args, latestArgs...)
	}
	if filters.Fingerprint != "" {
		conditions = append(conditions, "f.fingerprint = ?")
		args = append(args, filters.Fingerprint)
	}
	if filters.Tool != "" {
		conditions = append(conditions, "f.tool = ?")
		args = append(args, filters.Tool)
	}
	if filters.Severity != "" {
		conditions = append(conditions, "f.severity = ?")
		args = append(args, filters.Severity)
	}
	if filters.Status != "" {
		conditions = append(conditions, "f.status = ?")
		args = append(args, filters.Status)
	}
	if filters.FilePath != "" {
		conditions = append(conditions, "f.file_path LIKE ? ESCAPE '\\'")
		args = append(args, database.EscapeLike(filters.FilePath)+"%")
	}

	return " WHERE " + strings.Join(conditions, " AND "), args
}
