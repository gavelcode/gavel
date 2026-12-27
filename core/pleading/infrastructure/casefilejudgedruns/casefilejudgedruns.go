package casefilejudgedruns

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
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

func (r *Resolver) JudgedRunOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, commit pleadingvo.Commit, branch projectvo.Branch) (pleadingvo.JudgedRun, bool, error) {
	query, err := latestverdicts.NewQuery(tenantID.String(), []latestverdicts.AskedCommit{{ProjectID: projectID.String(), CommitSHA: commit.String(), Branch: branch.String()}}, false)
	if err != nil {
		return pleadingvo.JudgedRun{}, false, fmt.Errorf("judged run query: %w", err)
	}
	result, err := r.verdicts.Execute(ctx, query)
	if err != nil {
		return pleadingvo.JudgedRun{}, false, fmt.Errorf("latest verdict of the commit: %w", err)
	}
	caseFileBranch, err := casefilevo.NewBranch(branch.String())
	if err != nil {
		return pleadingvo.JudgedRun{}, false, fmt.Errorf("branch of the judged run: %w", err)
	}
	verdict, found := result.Verdicts[latestverdicts.ProjectCommit{ProjectID: projectID, CommitSHA: commit.String(), Branch: caseFileBranch}]
	if !found || verdict.Outcome == "" {
		return pleadingvo.JudgedRun{}, false, nil
	}
	run, err := pleadingvo.NewJudgedRun(commit, branch, verdict.StartedAt)
	if err != nil {
		return pleadingvo.JudgedRun{}, false, fmt.Errorf("judged run of commit %s: %w", commit, err)
	}
	return run, true, nil
}
