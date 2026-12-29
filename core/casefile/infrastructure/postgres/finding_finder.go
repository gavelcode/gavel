package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

const reportThatStands = "f.stands"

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
	err := database.ReadInOneView(ctx, q.db, "the finding list", func(transaction *database.Tx) error {
		var err error
		items, total, err = listFindingsIn(ctx, transaction, tenantID, filters, limit, offset)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list findings: %w", err)
	}
	return items, total, nil
}

func listFindingsIn(ctx context.Context, transaction *database.Tx, tenantID tenant.TenantID, filters findinglist.Filters, limit, offset int) (items []findinglist.FindingView, total int, err error) {
	if !filters.CaseFileID.IsZero() {
		var stored bool
		if err := transaction.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM casefiles WHERE id = ? AND tenant_id = ?)",
			filters.CaseFileID.String(), tenantID.UUID()).Scan(&stored); err != nil {
			return nil, 0, fmt.Errorf("look for the run %s of the findings: %w", filters.CaseFileID, err)
		}
		if !stored {
			return nil, 0, fmt.Errorf("%w: %s", findinglist.ErrUnknownRun, filters.CaseFileID)
		}
	}
	if filters.CaseFileID.IsZero() {
		shownOnes, err := shownFollowed(ctx, transaction, tenantID, filters.Followed)
		if err != nil {
			return nil, 0, err
		}
		filters.Followed = shownOnes
	}
	where, args := buildFindingWhere(tenantID, filters)
	countQuery := "SELECT COUNT(*) FROM findings f" + where
	if err := transaction.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count findings: %w", err)
	}

	dataQuery := `
		SELECT f.tool, f.rule_id, f.severity, f.file_path, f.line,
		       f.message, f.fingerprint, f.status,
		       COALESCE(e.source, '') as source,
		       COALESCE(cf.commit_sha, '') as commit_sha,
		       COALESCE(cf.branch, '') as branch,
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
		return nil, 0, fmt.Errorf("query findings: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			items, total, err = nil, 0, errors.Join(err, fmt.Errorf("close the findings: %w", closeErr))
		}
	}()

	for rows.Next() {
		var findingView findinglist.FindingView
		if err := rows.Scan(&findingView.Tool, &findingView.RuleID, &findingView.Severity, &findingView.FilePath,
			&findingView.Line, &findingView.Message, &findingView.FingerprintID, &findingView.Status, &findingView.Source,
			&findingView.CommitSHA, &findingView.Branch, &findingView.ProjectID, &findingView.CaseFileID); err != nil {
			return nil, 0, fmt.Errorf("scan a finding: %w", err)
		}
		items = append(items, findingView)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read the findings: %w", err)
	}
	return items, total, nil
}

func shownFollowed(ctx context.Context, transaction *database.Tx, tenantID tenant.TenantID, followed []findinglist.ProjectBranch) ([]findinglist.ProjectBranch, error) {
	projects := make([]followedProject, 0, len(followed))
	for _, pair := range followed {
		project, err := followedProjectOf(pair.ProjectID, pair.Branch, pair.Former)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	shown, err := shownBranchesOf(ctx, transaction, tenantID, projects)
	if err != nil {
		return nil, err
	}
	standing := make([]findinglist.ProjectBranch, 0, len(shown))
	for _, pair := range followed {
		if found, ok := shown[pair.ProjectID.String()]; ok {
			standing = append(standing, findinglist.ProjectBranch{ProjectID: pair.ProjectID, Branch: found.Branch()})
		}
	}
	return standing, nil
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
		           ORDER BY ` + newestSeenCommitFirst("c") + `
		       ) AS recency
		FROM casefiles c
		WHERE c.tenant_id = ? AND ` + runThatIsTheStateOfTheProject + ` AND (` + strings.Join(pairs, " OR ") + `)
	) latest WHERE latest.recency = 1`
	return query, args
}

func buildFindingWhere(tenantID tenant.TenantID, filters findinglist.Filters) (string, []any) {
	conditions := []string{"f.casefile_id IN (SELECT id FROM casefiles WHERE tenant_id = ?)", reportThatStands}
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
	} else if len(filters.Followed) == 0 {
		conditions = append(conditions, "1 = 0")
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
	if !filters.Severity.IsZero() {
		conditions = append(conditions, "f.severity = ?")
		args = append(args, filters.Severity.String())
	}
	if !filters.Status.IsZero() {
		conditions = append(conditions, "f.status = ?")
		args = append(args, filters.Status.String())
	}
	if filters.FilePath != "" {
		conditions = append(conditions, "f.file_path ILIKE ? ESCAPE '\\'")
		args = append(args, "%"+database.EscapeLike(filters.FilePath)+"%")
	}

	return " WHERE " + strings.Join(conditions, " AND "), args
}
