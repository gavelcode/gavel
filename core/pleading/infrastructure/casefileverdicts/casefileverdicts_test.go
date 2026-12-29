package casefileverdicts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/pleading/application/get"
	"github.com/usegavel/gavel/core/pleading/application/list"
	"github.com/usegavel/gavel/core/pleading/infrastructure/casefileverdicts"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeFinder struct {
	verdicts    map[latestverdicts.ProjectCommit]latestverdicts.Verdict
	err         error
	tenantID    tenant.TenantID
	commits     []latestverdicts.ProjectCommit
	withRulings bool
}

func (f *fakeFinder) LatestVerdicts(_ context.Context, tenantID tenant.TenantID, commits []latestverdicts.ProjectCommit, withRulings bool) (map[latestverdicts.ProjectCommit]latestverdicts.Verdict, error) {
	f.tenantID, f.commits, f.withRulings = tenantID, commits, withRulings
	return f.verdicts, f.err
}

const (
	projectZero  = "33333333-3333-3333-3333-333333333330"
	projectOne   = "33333333-3333-3333-3333-333333333331"
	projectTwo   = "33333333-3333-3333-3333-333333333332"
	projectThree = "33333333-3333-3333-3333-333333333333"
	projectFour  = "33333333-3333-3333-3333-333333333334"
)

func idOf(t *testing.T, raw string) projectvo.ProjectID {
	t.Helper()
	id, err := projectvo.ParseProjectID(raw)
	require.NoError(t, err)
	return id
}

func branchOf(t *testing.T, raw string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(raw)
	require.NoError(t, err)
	return branch
}

func newResolver(finder *fakeFinder) *casefileverdicts.Resolver {
	return casefileverdicts.New(latestverdicts.NewHandler(finder))
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { casefileverdicts.New(nil) })
}

func TestVerdictsOfAsksTheCaseFileContextForTheCommitsWithoutRulings(t *testing.T) {
	passed := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	failed := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectTwo), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	unjudged := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectThree), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		passed:   {Outcome: "pass"},
		failed:   {Outcome: "fail"},
		unjudged: {},
	}}

	gates, err := newResolver(finder).VerdictsOf(context.Background(), testTenant, []list.ProjectCommit{
		{ProjectID: projectOne, CommitSHA: "sha", Branch: "feature"}, {ProjectID: projectTwo, CommitSHA: "sha", Branch: "feature"}, {ProjectID: projectThree, CommitSHA: "sha", Branch: "feature"}, {ProjectID: projectFour, CommitSHA: "sha", Branch: "feature"},
	})

	require.NoError(t, err)
	assert.Equal(t, map[list.ProjectCommit]list.GateResult{
		{ProjectID: projectOne, CommitSHA: "sha", Branch: "feature"}: {Passed: true},
		{ProjectID: projectTwo, CommitSHA: "sha", Branch: "feature"}: {Passed: false},
	}, gates)
	assert.Equal(t, testTenant, finder.tenantID)
	assert.Len(t, finder.commits, 4)
	assert.False(t, finder.withRulings)
}

func TestVerdictsOfReportsAFailure(t *testing.T) {
	cause := errors.New("down")

	_, err := newResolver(&fakeFinder{err: cause}).VerdictsOf(context.Background(), testTenant, []list.ProjectCommit{{ProjectID: projectZero, CommitSHA: "sha", Branch: "feature"}})

	require.ErrorIs(t, err, cause)
}

func TestVerdictsOfRejectsAnIncompleteCommit(t *testing.T) {
	_, err := newResolver(&fakeFinder{}).VerdictsOf(context.Background(), testTenant, []list.ProjectCommit{{ProjectID: projectZero, Branch: "feature"}})

	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)
	assert.Equal(t, failure.Internal, failure.Of(err))
	assert.ErrorContains(t, err, "cannot be read")
}

func TestVerdictOfGivesTheFactsOfEachConditionOfEachRuling(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		commit: {Outcome: "fail", Rulings: []latestverdicts.Ruling{
			{Subtype: "coverage", State: "failed", Detail: "88.0% coverage (min 90.0%); coverage delta -1.0% (min 0.0%)", Conditions: []latestverdicts.Condition{
				{Name: "coverage", Operator: "at_least", Measured: 88, MeasuredText: "88.0%", Limit: 90, LimitText: "90.0%", Unit: "percent", Passed: false},
				{Name: "coverage change", Operator: "at_least", Measured: -1, MeasuredText: "-1.0%", Limit: 0, LimitText: "0.0%", Unit: "percent", Passed: false},
			}},
			{Subtype: "code_quality", State: "passed", Conditions: []latestverdicts.Condition{
				{Name: "errors", Operator: "at_most", Measured: 0, MeasuredText: "0", Limit: 0, LimitText: "0", Unit: "count", Passed: true},
				{Name: "warnings", Operator: "at_most", Measured: 2, MeasuredText: "2", Limit: 5, LimitText: "5", Unit: "count", Passed: true},
			}},
			{Subtype: "architecture", State: "passed", Conditions: []latestverdicts.Condition{
				{Name: "violations", Operator: "at_most", Measured: 2, MeasuredText: "2", Limit: 5, LimitText: "5", Unit: "count", Passed: true},
				{Name: "resolved", Operator: "at_least", Measured: 3, MeasuredText: "3", Limit: 1, LimitText: "1", Unit: "count", Passed: true},
			}},
			{Subtype: "new_code_coverage", State: "passed", Conditions: []latestverdicts.Condition{
				{Name: "new code coverage", Operator: "at_least", Measured: 85.3, MeasuredText: "85.3%", Limit: 80, LimitText: "80.0%", Unit: "percent", Passed: true},
			}},
		}},
	}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, projectOne, "sha", "feature")

	require.NoError(t, err)
	require.NotNil(t, gate)
	assert.False(t, gate.Passed)
	assert.Equal(t, []get.GateCondition{
		{Subject: "coverage", Name: "coverage", Operator: "at_least", MeasuredText: "88.0%", LimitText: "90.0%", State: "failed"},
		{Subject: "coverage", Name: "coverage change", Operator: "at_least", MeasuredText: "-1.0%", LimitText: "0.0%", State: "failed"},
		{Subject: "code_quality", Name: "errors", Operator: "at_most", MeasuredText: "0", LimitText: "0", State: "passed"},
		{Subject: "code_quality", Name: "warnings", Operator: "at_most", MeasuredText: "2", LimitText: "5", State: "passed"},
		{Subject: "architecture", Name: "violations", Operator: "at_most", MeasuredText: "2", LimitText: "5", State: "passed"},
		{Subject: "architecture", Name: "resolved", Operator: "at_least", MeasuredText: "3", LimitText: "1", State: "passed"},
		{Subject: "new_code_coverage", Name: "new code coverage", Operator: "at_least", MeasuredText: "85.3%", LimitText: "80.0%", State: "passed"},
	}, gate.Conditions)
	assert.True(t, finder.withRulings)
	assert.Equal(t, []latestverdicts.ProjectCommit{commit}, finder.commits)
}

func TestVerdictOfGivesARulingWithoutNumbersOneRowWithItsDetail(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		commit: {Outcome: "fail", Rulings: []latestverdicts.Ruling{
			{Subtype: "tests", State: "failed", Detail: "tests failed"},
			{Subtype: "license", State: "failed", Detail: "forbidden licenses: dep (GPL-3.0)"},
			{Subtype: "code_quality", State: "passed"},
		}},
	}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, projectOne, "sha", "feature")

	require.NoError(t, err)
	assert.Equal(t, []get.GateCondition{
		{Subject: "tests", Detail: "tests failed", State: "failed"},
		{Subject: "license", Detail: "forbidden licenses: dep (GPL-3.0)", State: "failed"},
		{Subject: "code_quality", State: "passed"},
	}, gate.Conditions)
}

func TestVerdictOfIsPassedWhenTheOutcomeIsPass(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{commit: {Outcome: "pass"}}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, projectOne, "sha", "feature")

	require.NoError(t, err)
	require.NotNil(t, gate)
	assert.True(t, gate.Passed)
	assert.Empty(t, gate.Conditions)
}

func TestVerdictOfHasNoGateResultWithoutCaseFileOrJudgment(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{commit: {}}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, projectOne, "sha", "feature")
	require.NoError(t, err)
	assert.Nil(t, gate)

	gate, err = newResolver(&fakeFinder{}).VerdictOf(context.Background(), testTenant, projectTwo, "sha", "feature")
	require.NoError(t, err)
	assert.Nil(t, gate)
}

func TestVerdictOfReportsAFailure(t *testing.T) {
	cause := errors.New("down")

	_, err := newResolver(&fakeFinder{err: cause}).VerdictOf(context.Background(), testTenant, projectZero, "sha", "feature")

	require.ErrorIs(t, err, cause)
}

func TestVerdictOfDoesNotShowAsMetARulingThatWasNotEvaluatedOrIncompleteButShowsAsMetTheConditionMeasuredAndMet(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		commit: {CaseFileID: "run-9", Outcome: "pass", Rulings: []latestverdicts.Ruling{
			{Subtype: "coverage", State: "not_evaluated"},
			{Subtype: "tool_execution", State: "incomplete", Detail: "incomplete analysis: 1 of 3 files"},
			{Subtype: "tests", State: "passed", Detail: "ok"},
			{Subtype: "new_code_coverage", State: "incomplete", Conditions: []latestverdicts.Condition{
				{Name: "new code coverage", Operator: "at_least", Measured: 90, MeasuredText: "90.0%", Limit: 80, LimitText: "80.0%", Unit: "percent", Passed: true},
			}},
		}},
	}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, projectOne, "sha", "feature")

	require.NoError(t, err)
	assert.Equal(t, "run-9", gate.CaseFileID)
	states := make([]string, 0, len(gate.Conditions))
	for _, condition := range gate.Conditions {
		states = append(states, condition.State)
	}
	assert.Equal(t, []string{"not_evaluated", "incomplete", "passed", "passed"}, states)
}

func TestVerdictsOfSaysWhichCaseFileEachVerdictCameFrom(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{commit: {CaseFileID: "run-9", Outcome: "pass"}}}

	gates, err := newResolver(finder).VerdictsOf(context.Background(), testTenant, []list.ProjectCommit{{ProjectID: projectOne, CommitSHA: "sha", Branch: "feature"}})

	require.NoError(t, err)
	assert.Equal(t, list.GateResult{Passed: true, CaseFileID: "run-9"}, gates[list.ProjectCommit{ProjectID: projectOne, CommitSHA: "sha", Branch: "feature"}])
}

func TestVerdictOfGivesTheFiguresAsCaseFileWroteThem(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		commit: {Outcome: "fail", Rulings: []latestverdicts.Ruling{
			{Subtype: "coverage", State: "failed", Conditions: []latestverdicts.Condition{
				{Name: "coverage", Operator: "at_least", Measured: 79.96, MeasuredText: "79.9%", Limit: 80, LimitText: "80.0%", Unit: "percent", Passed: false},
			}},
		}},
	}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, projectOne, "sha", "feature")

	require.NoError(t, err)
	require.Len(t, gate.Conditions, 1)
	assert.Equal(t, "79.9%", gate.Conditions[0].MeasuredText)
	assert.Equal(t, "80.0%", gate.Conditions[0].LimitText)
}

func TestTheGateResultSaysWhetherAGateJudgedTheRun(t *testing.T) {
	gated := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectOne), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	ungated := latestverdicts.ProjectCommit{ProjectID: idOf(t, projectTwo), CommitSHA: "sha", Branch: branchOf(t, "feature")}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		gated:   {Outcome: "pass", JudgedByGate: true},
		ungated: {Outcome: "pass"},
	}}
	resolver := newResolver(finder)

	gates, err := resolver.VerdictsOf(context.Background(), testTenant, []list.ProjectCommit{
		{ProjectID: projectOne, CommitSHA: "sha", Branch: "feature"}, {ProjectID: projectTwo, CommitSHA: "sha", Branch: "feature"},
	})
	require.NoError(t, err)
	assert.True(t, gates[list.ProjectCommit{ProjectID: projectOne, CommitSHA: "sha", Branch: "feature"}].JudgedByGate)
	assert.False(t, gates[list.ProjectCommit{ProjectID: projectTwo, CommitSHA: "sha", Branch: "feature"}].JudgedByGate)

	gate, err := resolver.VerdictOf(context.Background(), testTenant, projectOne, "sha", "feature")
	require.NoError(t, err)
	assert.True(t, gate.JudgedByGate)
	gate, err = resolver.VerdictOf(context.Background(), testTenant, projectTwo, "sha", "feature")
	require.NoError(t, err)
	assert.False(t, gate.JudgedByGate)
}
