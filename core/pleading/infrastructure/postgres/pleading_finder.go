package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	prget "github.com/usegavel/gavel/core/pleading/application/get"
	prlist "github.com/usegavel/gavel/core/pleading/application/list"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	_ prlist.Finder = (*PleadingFinder)(nil)
	_ prget.Finder  = (*PleadingFinder)(nil)
)

const pleadingColumns = `pr.id, pr.project_id, pr.number, pr.title, pr.petitioner,
		       pr.source_branch, pr.target_branch, pr.commit_sha, pr.status,
		       pr.created_at, pr.updated_at`

type PleadingFinder struct {
	db *database.DB
}

func NewPleadingFinder(db *database.DB) *PleadingFinder {
	return &PleadingFinder{db: db}
}

func (q *PleadingFinder) ListByProject(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, status string, inProjects []projectvo.ProjectID, limit, offset int) ([]prlist.PleadingSummary, int, error) {
	where, args := buildPleadingFilter(tenantID, projectID, status, inProjects)

	var total int
	if err := q.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pleadings pr"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count pleadings: %w", err)
	}

	rows, err := q.db.QueryContext(ctx,
		"SELECT "+pleadingColumns+" FROM pleadings pr"+where+" ORDER BY pr.created_at DESC LIMIT ? OFFSET ?",
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list pleadings: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []prlist.PleadingSummary
	for rows.Next() {
		summary, err := scanPleadingSummary(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, summary)
	}
	return items, total, rows.Err()
}

func (q *PleadingFinder) GetByID(ctx context.Context, tenantID tenant.TenantID, pleadingID pleadingvo.PleadingID) (*prget.PleadingDetail, error) {
	row := q.db.QueryRowContext(ctx,
		"SELECT "+pleadingColumns+" FROM pleadings pr WHERE pr.id = ? AND pr.tenant_id = ?",
		pleadingID.String(), tenantID.UUID())

	var detail prget.PleadingDetail
	var createdAtStr, updatedAtStr string
	err := row.Scan(&detail.ID, &detail.ProjectID, &detail.Number, &detail.Title, &detail.Petitioner,
		&detail.SourceBranch, &detail.TargetBranch, &detail.CommitSHA, &detail.Status,
		&createdAtStr, &updatedAtStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", pleadingagg.ErrPleadingNotFound, pleadingID)
		}
		return nil, fmt.Errorf("get pleading: %w", err)
	}

	detail.CreatedAt, err = database.ParseTime(createdAtStr)
	if err != nil {
		return nil, fmt.Errorf("pleading %s created_at: %w", detail.ID, err)
	}
	detail.UpdatedAt, err = database.ParseTime(updatedAtStr)
	if err != nil {
		return nil, fmt.Errorf("pleading %s updated_at: %w", detail.ID, err)
	}
	return &detail, nil
}

func buildPleadingFilter(tenantID tenant.TenantID, projectID projectvo.ProjectID, status string, inProjects []projectvo.ProjectID) (where string, args []any) {
	conditions := []string{"pr.tenant_id = ?"}
	args = []any{tenantID.UUID()}

	if len(inProjects) > 0 {
		conditions = append(conditions, "pr.project_id IN ("+placeholders(len(inProjects))+")")
		for _, id := range inProjects {
			args = append(args, id.String())
		}
	}
	if !projectID.IsZero() {
		conditions = append(conditions, "pr.project_id = ?")
		args = append(args, projectID.String())
	}
	if status != "" {
		conditions = append(conditions, "pr.status = ?")
		args = append(args, status)
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func placeholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

func scanPleadingSummary(rows *sql.Rows) (prlist.PleadingSummary, error) {
	var summary prlist.PleadingSummary
	var createdAtStr, updatedAtStr string

	err := rows.Scan(&summary.ID, &summary.ProjectID, &summary.Number, &summary.Title, &summary.Petitioner,
		&summary.SourceBranch, &summary.TargetBranch, &summary.CommitSHA, &summary.Status,
		&createdAtStr, &updatedAtStr)
	if err != nil {
		return prlist.PleadingSummary{}, fmt.Errorf("scan pleading: %w", err)
	}

	summary.CreatedAt, err = database.ParseTime(createdAtStr)
	if err != nil {
		return prlist.PleadingSummary{}, fmt.Errorf("pleading %s created_at: %w", summary.ID, err)
	}
	summary.UpdatedAt, err = database.ParseTime(updatedAtStr)
	if err != nil {
		return prlist.PleadingSummary{}, fmt.Errorf("pleading %s updated_at: %w", summary.ID, err)
	}
	return summary, nil
}
