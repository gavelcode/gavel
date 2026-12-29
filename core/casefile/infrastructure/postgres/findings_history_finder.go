package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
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
		for position := range items {
			none := 0
			items[position].TotalFindings = &none
		}
		return items, nil
	}

	args := make([]any, 0, 2*len(days)+2*len(followed)+1)
	dayRows := make([]string, 0, len(days))
	for position, day := range days {
		dayRows = append(dayRows, "(CAST(? AS INTEGER), CAST(? AS TEXT))")
		args = append(args, position, storedMoment(day.AddDate(0, 0, 1)))
	}
	scopeRows := make([]string, 0, len(followed))
	for _, pair := range followed {
		scopeRows = append(scopeRows, "(CAST(? AS UUID), CAST(? AS TEXT), FALSE)")
		args = append(args, pair.ProjectID.String(), pair.Branch.String())
		for _, former := range pair.Former {
			scopeRows = append(scopeRows, "(CAST(? AS UUID), CAST(? AS TEXT), TRUE)")
			args = append(args, pair.ProjectID.String(), former.String())
		}
	}
	args = append(args, tenantID.UUID(), tenantID.UUID(), tenantID.UUID())

	rows, err := f.db.QueryContext(ctx, `
		WITH days(position, day_end) AS (VALUES `+strings.Join(dayRows, ", ")+`),
		     scope(project_id, branch, former) AS (VALUES `+strings.Join(scopeRows, ", ")+`)
		SELECT d.position, SUM(latest.total_findings),
		       EXISTS (
		           SELECT 1 FROM casefiles c
		           JOIN scope s ON s.project_id = c.project_id AND s.branch = c.branch
		           WHERE c.tenant_id = ? AND `+runThatIsTheStateOfTheProject+`
		             AND c.commit_seen_at < d.day_end
		       )
		FROM days d
		LEFT JOIN LATERAL (
		    SELECT DISTINCT ON (c.project_id) c.project_id, c.total_findings
		    FROM casefiles c
		    JOIN scope s ON s.project_id = c.project_id AND s.branch = c.branch
		    WHERE c.tenant_id = ? AND `+runThatIsTheStateOfTheProject+`
		      AND c.total_findings IS NOT NULL
		      AND c.commit_seen_at < d.day_end
		      AND (NOT s.former OR NOT EXISTS (
		          SELECT 1 FROM casefiles newest_run
		          JOIN scope cs ON cs.project_id = newest_run.project_id AND cs.branch = newest_run.branch AND NOT cs.former
		          WHERE newest_run.tenant_id = ? AND newest_run.project_id = c.project_id
		            AND `+strings.ReplaceAll(runThatIsTheStateOfTheProject, "c.", "newest_run.")+`
		            AND newest_run.total_findings IS NOT NULL
		            AND newest_run.commit_seen_at < d.day_end
		      ))
		    ORDER BY c.project_id, `+newestSeenCommitFirst("c")+`
		) latest ON TRUE
		GROUP BY d.position, d.day_end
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
		var total sql.NullInt64
		var anyRun bool
		if scanErr := rows.Scan(&position, &total, &anyRun); scanErr != nil {
			return nil, fmt.Errorf("scan findings history: %w", scanErr)
		}
		if position < 0 || position >= len(items) {
			return nil, fmt.Errorf("findings history answered day %d of %d", position, len(items))
		}
		switch {
		case total.Valid:
			count := int(total.Int64)
			items[position].TotalFindings = &count
		case !anyRun:
			none := 0
			items[position].TotalFindings = &none
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read findings history: %w", err)
	}
	return items, nil
}
