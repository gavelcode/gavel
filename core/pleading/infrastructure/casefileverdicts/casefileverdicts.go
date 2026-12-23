package casefileverdicts

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/application/get"
	"github.com/usegavel/gavel/core/pleading/application/list"
)

var (
	_ list.Verdicts = (*Resolver)(nil)
	_ get.Verdicts  = (*Resolver)(nil)
)

const outcomePass = "pass"

var (
	detailPatternPercent = regexp.MustCompile(`^([\d.]+%) .+ \(min ([\d.]+%)\)$`)
	detailPatternCount   = regexp.MustCompile(`^(\d+) .+ \((?:max|threshold:?) (\d+)\)$`)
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
	asked := make([]latestverdicts.ProjectCommit, 0, len(commits))
	for _, commit := range commits {
		asked = append(asked, latestverdicts.ProjectCommit{ProjectID: commit.ProjectID, CommitSHA: commit.CommitSHA})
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
		gates[list.ProjectCommit{ProjectID: commit.ProjectID, CommitSHA: commit.CommitSHA}] = list.GateResult{Passed: verdict.Outcome == outcomePass}
	}
	return gates, nil
}

func (r *Resolver) VerdictOf(ctx context.Context, tenantID tenant.TenantID, projectID, commitSHA string) (*get.GateResult, error) {
	commit := latestverdicts.ProjectCommit{ProjectID: projectID, CommitSHA: commitSHA}
	result, err := r.latest(ctx, tenantID, []latestverdicts.ProjectCommit{commit}, true)
	if err != nil {
		return nil, err
	}
	verdict, found := result.Verdicts[commit]
	if !found || verdict.Outcome == "" {
		return nil, nil
	}
	gate := &get.GateResult{Passed: verdict.Outcome == outcomePass}
	for _, ruling := range verdict.Rulings {
		gate.Conditions = append(gate.Conditions, conditionOf(ruling))
	}
	return gate, nil
}

func (r *Resolver) latest(ctx context.Context, tenantID tenant.TenantID, commits []latestverdicts.ProjectCommit, withRulings bool) (latestverdicts.Result, error) {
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

func conditionOf(ruling latestverdicts.Ruling) get.GateCondition {
	condition := get.GateCondition{
		Label:    labelOf(ruling.Subtype),
		Operator: ">=",
		Value:    ruling.Detail,
		Passed:   ruling.Passed,
	}
	if match := detailPatternPercent.FindStringSubmatch(ruling.Detail); match != nil {
		condition.Value, condition.Threshold = match[1], match[2]
	} else if match := detailPatternCount.FindStringSubmatch(ruling.Detail); match != nil {
		condition.Value, condition.Threshold, condition.Operator = match[1], match[2], "<="
	}
	return condition
}

func labelOf(subtype string) string {
	label := strings.ReplaceAll(subtype, "_", " ")
	if label == "" {
		return label
	}
	return strings.ToUpper(label[:1]) + label[1:]
}
