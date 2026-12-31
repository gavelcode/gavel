package judgeworkspace

import (
	"context"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
)

func runProject(
	ctx context.Context,
	deps runDeps,
	workspace string,
	collected collectevidence.Result,
	tenantID, projectID, projectName, commitSHA, branch string,
	startedAt time.Time,
	opts runOptions,
) (ProjectResult, error) {
	if opts.ServerJudges(deps.Server != nil) {
		return runServer(ctx, deps, workspace, collected, tenantID, projectID, projectName, commitSHA, branch, startedAt, opts)
	}
	local := opts
	if deps.Server != nil && len(opts.UncommittedChanges) > 0 {
		local.NoBaselineUpdate = true
	}
	result, err := runLocal(ctx, deps, workspace, collected, tenantID, projectID, projectName, commitSHA, branch, startedAt, local)
	if err != nil {
		return ProjectResult{}, err
	}
	result.PullRequestNotFiled = pullRequestNotFiled(opts, deps.Server != nil, branch)
	return result, nil
}
