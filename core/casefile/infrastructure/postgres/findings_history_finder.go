package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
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

type measuredBranch struct {
	branch casefilevo.Branch
	total  int
}

func (f *FindingsHistoryFinder) TotalsByDay(ctx context.Context, tenantID tenant.TenantID, followed []listfindings.ProjectBranch, days []time.Time) (items []findingshistory.Day, err error) {
	items = make([]findingshistory.Day, 0, len(days))
	for _, day := range days {
		items = append(items, findingshistory.Day{Date: day})
	}
	if len(days) == 0 || len(followed) == 0 {
		return items, nil
	}
	rules, err := followedRulesOf(followed)
	if err != nil {
		return nil, err
	}

	args := make([]any, 0, 2*len(days)+2*len(followed)+1)
	dayRows := make([]string, 0, len(days))
	for position, day := range days {
		dayRows = append(dayRows, "(CAST(? AS INTEGER), CAST(? AS TEXT))")
		args = append(args, position, storedMoment(day.AddDate(0, 0, 1)))
	}
	scopeRows := make([]string, 0, len(followed))
	for _, pair := range followed {
		for _, branch := range append([]casefilevo.Branch{pair.Branch}, pair.Former...) {
			scopeRows = append(scopeRows, "(CAST(? AS UUID), CAST(? AS TEXT))")
			args = append(args, pair.ProjectID.String(), branch.String())
		}
	}
	args = append(args, tenantID.UUID())

	rows, err := f.db.QueryContext(ctx, `
		WITH days(position, day_end) AS (VALUES `+strings.Join(dayRows, ", ")+`),
		     scope(project_id, branch) AS (VALUES `+strings.Join(scopeRows, ", ")+`)
		SELECT d.position, s.project_id, s.branch, latest.total_findings
		FROM days d
		CROSS JOIN scope s
		JOIN LATERAL (
		    SELECT c.total_findings
		    FROM casefiles c
		    WHERE c.tenant_id = ? AND c.project_id = s.project_id AND c.branch = s.branch
		      AND `+runThatIsTheStateOfTheProject+`
		      AND c.total_findings IS NOT NULL
		      AND c.commit_seen_at < d.day_end
		    ORDER BY `+newestSeenCommitFirst("c")+`
		    LIMIT 1
		) latest ON TRUE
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

	measured := make([]map[string][]measuredBranch, len(items))
	for rows.Next() {
		var position int
		var projectID, branchName string
		var total sql.NullInt64
		if scanErr := rows.Scan(&position, &projectID, &branchName, &total); scanErr != nil {
			return nil, fmt.Errorf("scan findings history: %w", scanErr)
		}
		if position < 0 || position >= len(items) {
			return nil, fmt.Errorf("findings history answered day %d of %d", position, len(items))
		}
		branch, parseErr := casefilevo.NewBranch(branchName)
		if parseErr != nil || !total.Valid {
			return nil, database.Unreadable("findings history", fmt.Errorf("branch %q of project %s with total %v", branchName, projectID, total))
		}
		if measured[position] == nil {
			measured[position] = make(map[string][]measuredBranch)
		}
		measured[position][projectID] = append(measured[position][projectID], measuredBranch{branch: branch, total: int(total.Int64)})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read findings history: %w", err)
	}

	for position := range items {
		fillDay(&items[position], rules, measured[position])
	}
	return items, nil
}

func followedRulesOf(followed []listfindings.ProjectBranch) (map[string]judgingpolicy.Followed, error) {
	rules := make(map[string]judgingpolicy.Followed, len(followed))
	for _, pair := range followed {
		rule, err := judgingpolicy.Follow(pair.Branch, pair.Former...)
		if err != nil {
			return nil, fmt.Errorf("branches followed by project %s: %w", pair.ProjectID, err)
		}
		rules[pair.ProjectID.String()] = rule
	}
	return rules, nil
}

func fillDay(day *findingshistory.Day, rules map[string]judgingpolicy.Followed, measured map[string][]measuredBranch) {
	var sum int
	var looked bool
	for projectID, rule := range rules {
		withRuns := make([]casefilevo.Branch, 0, len(measured[projectID]))
		for _, each := range measured[projectID] {
			withRuns = append(withRuns, each.branch)
		}
		shown, found := rule.Showing(withRuns)
		if !found {
			continue
		}
		for _, each := range measured[projectID] {
			if each.branch.Equal(shown.Branch()) {
				sum += each.total
				looked = true
			}
		}
		if shown.StandsIn() && !slices.Contains(day.FormerBranches, shown.Branch().String()) {
			day.FormerBranches = append(day.FormerBranches, shown.Branch().String())
		}
	}
	slices.Sort(day.FormerBranches)
	if looked {
		day.TotalFindings = &sum
	}
}
