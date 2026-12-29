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
		       pr.source_branch, pr.target_branch, pr.commit_sha, pr.run_branch,
		       pr.created_at, pr.updated_at`

type PleadingFinder struct {
	db *database.DB
}

func NewPleadingFinder(db *database.DB) *PleadingFinder {
	return &PleadingFinder{db: db}
}

func (q *PleadingFinder) ListByProject(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, inProjects []projectvo.ProjectID, limit, offset int) ([]prlist.PleadingSummary, int, error) {
	where, args := buildPleadingFilter(tenantID, projectID, inProjects)

	var items []prlist.PleadingSummary
	var total int
	err := database.ReadInOneView(ctx, q.db, "the pleading list", func(transaction *database.Tx) error {
		var err error
		items, total, err = listPleadingsIn(ctx, transaction, where, args, limit, offset)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list the pleadings: %w", err)
	}
	return items, total, nil
}

func listPleadingsIn(ctx context.Context, transaction *database.Tx, where string, args []any, limit, offset int) (items []prlist.PleadingSummary, total int, err error) {
	if err := transaction.QueryRowContext(ctx, "SELECT COUNT(*) FROM pleadings pr"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count pleadings: %w", err)
	}

	rows, err := transaction.QueryContext(ctx,
		"SELECT "+pleadingColumns+" FROM pleadings pr"+where+" ORDER BY pr.updated_at DESC, pr.id LIMIT ? OFFSET ?",
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list pleadings: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			items, total, err = nil, 0, fmt.Errorf("close the pleadings: %w", closeErr)
		}
	}()

	for rows.Next() {
		var summary prlist.PleadingSummary
		if err := rows.Scan(&summary.ID, &summary.ProjectID, &summary.Number, &summary.Title, &summary.Petitioner,
			&summary.SourceBranch, &summary.TargetBranch, &summary.CommitSHA, &summary.RunBranch,
			&summary.FiledAt, &summary.AmendedAt); err != nil {
			return nil, 0, fmt.Errorf("scan pleading: %w", err)
		}
		summary.FiledAt, summary.AmendedAt = summary.FiledAt.UTC(), summary.AmendedAt.UTC()
		items = append(items, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read pleadings: %w", err)
	}
	return items, total, nil
}

func (q *PleadingFinder) GetByID(ctx context.Context, tenantID tenant.TenantID, pleadingID pleadingvo.PleadingID) (*prget.PleadingDetail, error) {
	row := q.db.QueryRowContext(ctx,
		"SELECT "+pleadingColumns+" FROM pleadings pr WHERE pr.id = ? AND pr.tenant_id = ?",
		pleadingID.String(), tenantID.UUID())

	var detail prget.PleadingDetail
	err := row.Scan(&detail.ID, &detail.ProjectID, &detail.Number, &detail.Title, &detail.Petitioner,
		&detail.SourceBranch, &detail.TargetBranch, &detail.CommitSHA, &detail.RunBranch,
		&detail.FiledAt, &detail.AmendedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", pleadingagg.ErrPleadingNotFound, pleadingID)
	}
	if err != nil {
		return nil, fmt.Errorf("get pleading: %w", err)
	}
	detail.FiledAt, detail.AmendedAt = detail.FiledAt.UTC(), detail.AmendedAt.UTC()
	return &detail, nil
}

func buildPleadingFilter(tenantID tenant.TenantID, projectID projectvo.ProjectID, inProjects []projectvo.ProjectID) (where string, args []any) {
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
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func placeholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}
