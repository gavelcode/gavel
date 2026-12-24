package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var _ findingshistory.Finder = (*FindingsHistoryFinder)(nil)

type FindingsHistoryFinder struct {
	db *database.DB
}

func NewFindingsHistoryFinder(db *database.DB) *FindingsHistoryFinder {
	return &FindingsHistoryFinder{db: db}
}

func (f *FindingsHistoryFinder) TotalsByDay(ctx context.Context, tenantID tenant.TenantID, followed []listfindings.ProjectBranch, days []time.Time) (items []findingshistory.Day, err error) {
	items = make([]findingshistory.Day, 0, len(days))
	for _, day := range days {
		items = append(items, findingshistory.Day{Date: day})
	}
	if len(days) == 0 || len(followed) == 0 {
		return items, nil
	}

	args := make([]any, 0, 2*len(days)+2*len(followed)+1)
	dayRows := make([]string, 0, len(days))
	for position, day := range days {
		dayRows = append(dayRows, "(CAST(? AS INTEGER), CAST(? AS TEXT))")
		args = append(args, position, day.AddDate(0, 0, 1).UTC().Format(time.RFC3339))
	}
	scopeRows := make([]string, 0, len(followed))
	for _, pair := range followed {
		scopeRows = append(scopeRows, "(CAST(? AS UUID), CAST(? AS TEXT))")
		args = append(args, pair.ProjectID.String(), pair.Branch.String())
	}
	args = append(args, tenantID.UUID())

	rows, err := f.db.QueryContext(ctx, `
		WITH days(position, day_end) AS (VALUES `+strings.Join(dayRows, ", ")+`),
		     scope(project_id, branch) AS (VALUES `+strings.Join(scopeRows, ", ")+`)
		SELECT d.position, COALESCE(SUM(latest.total_findings), 0)
		FROM days d
		LEFT JOIN LATERAL (
		    SELECT DISTINCT ON (c.project_id) c.project_id, c.total_findings
		    FROM casefiles c
		    JOIN scope s ON s.project_id = c.project_id AND s.branch = c.branch
		    WHERE c.tenant_id = ? AND c.verdict_outcome IS NOT NULL AND c.verdict_outcome <> ''
		      AND c.commit_seen_at < d.day_end
		    ORDER BY c.project_id, c.commit_seen_at DESC, c.started_at DESC, c.created_at DESC, c.id
		) latest ON TRUE
		GROUP BY d.position
		ORDER BY d.position
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("query findings history: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			items, err = nil, fmt.Errorf("close findings history: %w", closeErr)
		}
	}()

	for rows.Next() {
		var position int
		var total int64
		if scanErr := rows.Scan(&position, &total); scanErr != nil {
			return nil, fmt.Errorf("scan findings history: %w", scanErr)
		}
		if position < 0 || position >= len(items) {
			return nil, fmt.Errorf("findings history answered day %d of %d", position, len(items))
		}
		items[position].TotalFindings = int(total)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read findings history: %w", err)
	}
	return items, nil
}
