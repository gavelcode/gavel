package casefileverdicts

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/application/get"
	"github.com/usegavel/gavel/core/pleading/application/list"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	_ list.Verdicts = (*Resolver)(nil)
	_ get.Verdicts  = (*Resolver)(nil)
)

const (
	outcomePass = "pass"
	statePassed = "passed"
	stateFailed = "failed"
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
	result, err := r.latest(ctx, tenantID, asked, false)
	if err != nil {
		return nil, err
	}
	gates := make(map[list.ProjectCommit]list.GateResult, len(result.Verdicts))
	for commit, verdict := range result.Verdicts {
		if verdict.Outcome == "" {
			continue
		}
		gates[list.ProjectCommit{ProjectID: commit.ProjectID.String(), CommitSHA: commit.CommitSHA, Branch: commit.Branch.String()}] = list.GateResult{Passed: verdict.Outcome == outcomePass, CaseFileID: verdict.CaseFileID}
	}
	return gates, nil
}

func (r *Resolver) VerdictOf(ctx context.Context, tenantID tenant.TenantID, projectID, commitSHA, branchName string) (*get.GateResult, error) {
	result, err := r.latest(ctx, tenantID, []latestverdicts.AskedCommit{{ProjectID: projectID, CommitSHA: commitSHA, Branch: branchName}}, true)
	if err != nil {
		return nil, err
	}
	parsed, err := projectvo.ParseProjectID(projectID)
	if err != nil {
		return nil, fmt.Errorf("project of the verdict: %w", err)
	}
	branch, err := casefilevo.NewBranch(branchName)
	if err != nil {
		return nil, fmt.Errorf("branch of the verdict: %w", err)
	}
	verdict, found := result.Verdicts[latestverdicts.ProjectCommit{ProjectID: parsed, CommitSHA: commitSHA, Branch: branch}]
	if !found || verdict.Outcome == "" {
		return nil, nil
	}
	gate := &get.GateResult{Passed: verdict.Outcome == outcomePass, CaseFileID: verdict.CaseFileID}
	for _, ruling := range verdict.Rulings {
		gate.Conditions = append(gate.Conditions, conditionsOf(ruling)...)
	}
	return gate, nil
}

func (r *Resolver) latest(ctx context.Context, tenantID tenant.TenantID, commits []latestverdicts.AskedCommit, withRulings bool) (latestverdicts.Result, error) {
	query, err := latestverdicts.NewQuery(tenantID.String(), commits, withRulings)
	if err != nil {
		return latestverdicts.Result{}, fmt.Errorf("latest verdicts query: %w", err)
	}
	result, err := r.verdicts.Execute(ctx, query)
	if err != nil {
		return latestverdicts.Result{}, fmt.Errorf("latest verdicts of the commits: %w", err)
	}
	return result, nil
}

func conditionsOf(ruling latestverdicts.Ruling) []get.GateCondition {
	if len(ruling.Conditions) == 0 {
		return []get.GateCondition{{Label: labelOf(ruling.Subtype), Value: ruling.Detail, State: ruling.State}}
	}
	conditions := make([]get.GateCondition, 0, len(ruling.Conditions))
	for _, condition := range ruling.Conditions {
		conditions = append(conditions, get.GateCondition{
			Label:     labelOfCondition(ruling.Subtype, condition.Name),
			Operator:  operatorSymbols[condition.Operator],
			Value:     formatted(condition.Measured, condition.Unit),
			Threshold: formatted(condition.Limit, condition.Unit),
			State:     conditionState(ruling.State, condition.Passed),
		})
	}
	return conditions
}

func conditionState(rulingState string, conditionPassed bool) string {
	if rulingState != stateFailed {
		return rulingState
	}
	if conditionPassed {
		return statePassed
	}
	return stateFailed
}

var operatorSymbols = map[string]string{
	"at_most":  "<=",
	"at_least": ">=",
}

func formatted(value float64, unit string) string {
	if unit == "percent" {
		return fmt.Sprintf("%.1f%%", value)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func labelOfCondition(subtype, name string) string {
	subjects := strings.ReplaceAll(subtype, "_", " ")
	if strings.HasPrefix(name, subjects) {
		return capitalised(name)
	}
	return capitalised(subjects + " " + name)
}

func labelOf(subtype string) string {
	return capitalised(strings.ReplaceAll(subtype, "_", " "))
}

func capitalised(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}
