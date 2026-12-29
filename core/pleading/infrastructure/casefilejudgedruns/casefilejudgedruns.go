package casefilejudgedruns

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/pleading/application/file"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ file.JudgedRuns = (*Resolver)(nil)

type Resolver struct {
	verdicts *latestverdicts.Handler
}

func New(verdicts *latestverdicts.Handler) *Resolver {
	if verdicts == nil {
		panic("casefilejudgedruns: latestverdicts handler must not be nil")
	}
	return &Resolver{verdicts: verdicts}
}

func (r *Resolver) JudgedRunOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, commit pleadingvo.Commit, branch pleadingvo.RunBranch) (pleadingvo.JudgedRun, bool, error) {
	query, err := latestverdicts.NewQuery(tenantID.String(), []latestverdicts.AskedCommit{{ProjectID: projectID.String(), CommitSHA: commit.String(), Branch: branch.String()}}, false)
	if err != nil {
		return pleadingvo.JudgedRun{}, false, fmt.Errorf("judged run query: %w", err)
	}
	result, err := r.verdicts.Execute(ctx, query)
	if err != nil {
		return pleadingvo.JudgedRun{}, false, fmt.Errorf("latest verdict of the commit: %w", err)
	}
	verdict, found := result.Of(projectID, commit.String(), branch.String())
	if !found || !verdict.Judged() {
		return pleadingvo.JudgedRun{}, false, nil
	}
	run, err := pleadingvo.NewJudgedRun(commit, branch, verdict.CommitSeenAt, verdict.StartedAt)
	if err != nil {
		return pleadingvo.JudgedRun{}, false, database.Unreadable("judged run of commit "+commit.String(), err)
	}
	return run, true, nil
}
