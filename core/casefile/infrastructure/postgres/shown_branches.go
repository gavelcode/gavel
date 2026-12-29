package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type reader interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type followedProject struct {
	projectID projectvo.ProjectID
	followed  judgingpolicy.Followed
}

func followedProjectOf(projectID projectvo.ProjectID, branch casefilevo.Branch, former []casefilevo.Branch) (followedProject, error) {
	rule, err := judgingpolicy.Follow(branch, former...)
	if err != nil {
		return followedProject{}, fmt.Errorf("branches followed by project %s: %w", projectID, err)
	}
	return followedProject{projectID: projectID, followed: rule}, nil
}

func shownBranchesOf(ctx context.Context, source reader, tenantID tenant.TenantID, projects []followedProject) (shown map[string]judgingpolicy.Shown, err error) {
	shown = make(map[string]judgingpolicy.Shown, len(projects))
	if len(projects) == 0 {
		return shown, nil
	}
	args := []any{tenantID.UUID()}
	conditions := make([]string, 0, len(projects))
	for _, project := range projects {
		branches := project.followed.Branches()
		conditions = append(conditions, "(c.project_id = ? AND c.branch IN ("+placeholders(len(branches))+"))")
		args = append(args, project.projectID.String())
		for _, branch := range branches {
			args = append(args, branch.String())
		}
	}
	rows, err := source.QueryContext(ctx, `
		SELECT DISTINCT c.project_id, c.branch
		FROM casefiles c
		WHERE c.tenant_id = ? AND `+runThatIsTheStateOfTheProject+` AND (`+strings.Join(conditions, " OR ")+`)
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("look for the branches that have a run: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			shown, err = nil, fmt.Errorf("close the branches that have a run: %w", closeErr)
		}
	}()
	withRuns := make(map[string][]casefilevo.Branch, len(projects))
	for rows.Next() {
		var projectID, name string
		if err := rows.Scan(&projectID, &name); err != nil {
			return nil, fmt.Errorf("scan a branch that has a run: %w", err)
		}
		branch, branchErr := casefilevo.NewBranch(name)
		if branchErr != nil {
			return nil, database.Unreadable("branch of a run of project "+projectID, branchErr)
		}
		withRuns[projectID] = append(withRuns[projectID], branch)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read the branches that have a run: %w", rowsErr)
	}
	for _, project := range projects {
		if found, ok := project.followed.Showing(withRuns[project.projectID.String()]); ok {
			shown[project.projectID.String()] = found
		}
	}
	return shown, nil
}
