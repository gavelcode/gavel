package casefileverdicts

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/pleading/application/get"
	"github.com/usegavel/gavel/core/pleading/application/list"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	_ list.Verdicts = (*Resolver)(nil)
	_ get.Verdicts  = (*Resolver)(nil)
)

type Resolver struct {
	verdicts *latestverdicts.Handler
}

func New(verdicts *latestverdicts.Handler) *Resolver {
	if verdicts == nil {
		panic("casefileverdicts: latestverdicts handler must not be nil")
	}
	return &Resolver{verdicts: verdicts}
}

func (r *Resolver) VerdictsOf(ctx context.Context, tenantID tenant.TenantID, commits []list.ProjectCommit) (map[list.ProjectCommit]list.GateResult, error) {
	asked := make([]latestverdicts.AskedCommit, 0, len(commits))
	for _, commit := range commits {
		asked = append(asked, latestverdicts.AskedCommit{ProjectID: commit.ProjectID, CommitSHA: commit.CommitSHA, Branch: commit.Branch})
	}
	result, err := r.latest(ctx, tenantID, asked, false, "commits of the pleadings")
	if err != nil {
		return nil, err
	}
	gates := make(map[list.ProjectCommit]list.GateResult, len(result.Verdicts))
	for commit, verdict := range result.Verdicts {
		if !verdict.Judged() {
			continue
		}
		gates[list.ProjectCommit{ProjectID: commit.ProjectID.String(), CommitSHA: commit.CommitSHA, Branch: commit.Branch.String()}] = list.GateResult{Passed: verdict.Approves(), JudgedByGate: verdict.JudgedByGate, CaseFileID: verdict.CaseFileID}
	}
	return gates, nil
}

func (r *Resolver) VerdictOf(ctx context.Context, tenantID tenant.TenantID, projectID, commitSHA, branchName string) (*get.GateResult, error) {
	stored := fmt.Sprintf("commit %s of project %s", commitSHA, projectID)
	result, err := r.latest(ctx, tenantID, []latestverdicts.AskedCommit{{ProjectID: projectID, CommitSHA: commitSHA, Branch: branchName}}, true, stored)
	if err != nil {
		return nil, err
	}
	parsed, err := projectvo.ParseProjectID(projectID)
	if err != nil {
		return nil, database.Unreadable(stored, fmt.Errorf("project of the verdict: %w", err))
	}
	verdict, found := result.Of(parsed, commitSHA, branchName)
	if !found || !verdict.Judged() {
		return nil, nil
	}
	gate := &get.GateResult{Passed: verdict.Approves(), JudgedByGate: verdict.JudgedByGate, CaseFileID: verdict.CaseFileID}
	for _, ruling := range verdict.Rulings {
		gate.Conditions = append(gate.Conditions, conditionsOf(ruling)...)
	}
	return gate, nil
}

func (r *Resolver) latest(
	ctx context.Context, tenantID tenant.TenantID, commits []latestverdicts.AskedCommit, withRulings bool, stored string,
) (latestverdicts.Result, error) {
	query, err := latestverdicts.NewQuery(tenantID.String(), commits, withRulings)
	if err != nil {
		return latestverdicts.Result{}, database.Unreadable(stored, fmt.Errorf("latest verdicts query: %w", err))
	}
	result, err := r.verdicts.Execute(ctx, query)
	if err != nil {
		return latestverdicts.Result{}, fmt.Errorf("latest verdicts of the commits: %w", err)
	}
	return result, nil
}

func conditionsOf(ruling latestverdicts.Ruling) []get.GateCondition {
	if len(ruling.Conditions) == 0 {
		return []get.GateCondition{{Subject: ruling.Subtype, Detail: ruling.Detail, State: ruling.State}}
	}
	conditions := make([]get.GateCondition, 0, len(ruling.Conditions))
	for _, condition := range ruling.Conditions {
		conditions = append(conditions, get.GateCondition{
			Subject:      ruling.Subtype,
			Name:         condition.Name,
			Operator:     condition.Operator,
			MeasuredText: condition.MeasuredText,
			LimitText:    condition.LimitText,
			State:        ruling.StateOf(condition),
		})
	}
	return conditions
}
