package pipeline

import (
	"context"
	"errors"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
)

func RunProject(
	ctx context.Context,
	deps Deps,
	workspace string,
	collected collectevidence.Result,
	tenantID, projectID, projectName, commitSHA, branch string,
	startedAt time.Time,
	opts Options,
) (Result, error) {
	if deps.ServerClient != nil && opts.NoBaselineUpdate && opts.RequireSubmit {
		return Result{}, errors.New("--require-submit cannot be used with a run that does not update the baseline (--no-baseline-update or --target-file)")
	}
	if deps.ServerClient != nil && !opts.NoBaselineUpdate && !opts.Quick {
		return RunServer(ctx, deps, workspace, collected, tenantID, projectID, projectName, commitSHA, branch, startedAt, opts)
	}
	return RunLocal(ctx, deps, workspace, collected, tenantID, projectID, projectName, commitSHA, branch, startedAt, opts)
}
