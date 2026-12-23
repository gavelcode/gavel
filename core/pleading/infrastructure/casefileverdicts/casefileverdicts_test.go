package casefileverdicts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/application/get"
	"github.com/usegavel/gavel/core/pleading/application/list"
	"github.com/usegavel/gavel/core/pleading/infrastructure/casefileverdicts"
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

func newResolver(finder *fakeFinder) *casefileverdicts.Resolver {
	return casefileverdicts.New(latestverdicts.NewHandler(finder))
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { casefileverdicts.New(nil) })
}

func TestVerdictsOfAsksTheCaseFileContextForTheCommitsWithoutRulings(t *testing.T) {
	passed := latestverdicts.ProjectCommit{ProjectID: "p-1", CommitSHA: "sha"}
	failed := latestverdicts.ProjectCommit{ProjectID: "p-2", CommitSHA: "sha"}
	unjudged := latestverdicts.ProjectCommit{ProjectID: "p-3", CommitSHA: "sha"}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		passed:   {Outcome: "pass"},
		failed:   {Outcome: "fail"},
		unjudged: {},
	}}

	gates, err := newResolver(finder).VerdictsOf(context.Background(), testTenant, []list.ProjectCommit{
		{ProjectID: "p-1", CommitSHA: "sha"}, {ProjectID: "p-2", CommitSHA: "sha"}, {ProjectID: "p-3", CommitSHA: "sha"}, {ProjectID: "p-4", CommitSHA: "sha"},
	})

	require.NoError(t, err)
	assert.Equal(t, map[list.ProjectCommit]list.GateResult{
		{ProjectID: "p-1", CommitSHA: "sha"}: {Passed: true},
		{ProjectID: "p-2", CommitSHA: "sha"}: {Passed: false},
	}, gates)
	assert.Equal(t, testTenant, finder.tenantID)
	assert.Len(t, finder.commits, 4)
	assert.False(t, finder.withRulings)
}

func TestVerdictsOfReportsAFailure(t *testing.T) {
	cause := errors.New("down")

	_, err := newResolver(&fakeFinder{err: cause}).VerdictsOf(context.Background(), testTenant, []list.ProjectCommit{{ProjectID: "p", CommitSHA: "sha"}})

	require.ErrorIs(t, err, cause)
}

func TestVerdictsOfRejectsAnIncompleteCommit(t *testing.T) {
	_, err := newResolver(&fakeFinder{}).VerdictsOf(context.Background(), testTenant, []list.ProjectCommit{{ProjectID: "p"}})

	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)
}

func TestVerdictOfTranslatesTheNumbersOfEachRulingIntoOneConditionEach(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: "p-1", CommitSHA: "sha"}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		commit: {Outcome: "fail", Rulings: []latestverdicts.Ruling{
			{Subtype: "coverage", Passed: false, Detail: "88.0% coverage (min 90.0%); coverage delta -1.0% (min 0.0%)", Conditions: []latestverdicts.Condition{
				{Name: "coverage", Operator: "at_least", Measured: 88, Limit: 90, Unit: "percent", Passed: false},
				{Name: "coverage change", Operator: "at_least", Measured: -1, Limit: 0, Unit: "percent", Passed: false},
			}},
			{Subtype: "code_quality", Passed: true, Conditions: []latestverdicts.Condition{
				{Name: "errors", Operator: "at_most", Measured: 0, Limit: 0, Unit: "count", Passed: true},
				{Name: "warnings", Operator: "at_most", Measured: 2, Limit: 5, Unit: "count", Passed: true},
			}},
			{Subtype: "architecture", Passed: true, Conditions: []latestverdicts.Condition{
				{Name: "violations", Operator: "at_most", Measured: 2, Limit: 5, Unit: "count", Passed: true},
				{Name: "resolved", Operator: "at_least", Measured: 3, Limit: 1, Unit: "count", Passed: true},
			}},
			{Subtype: "new_code_coverage", Passed: true, Conditions: []latestverdicts.Condition{
				{Name: "new code coverage", Operator: "at_least", Measured: 85.3, Limit: 80, Unit: "percent", Passed: true},
			}},
		}},
	}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, "p-1", "sha")

	require.NoError(t, err)
	require.NotNil(t, gate)
	assert.False(t, gate.Passed)
	assert.Equal(t, []get.GateCondition{
		{Label: "Coverage", Operator: ">=", Value: "88.0%", Threshold: "90.0%", Passed: false},
		{Label: "Coverage change", Operator: ">=", Value: "-1.0%", Threshold: "0.0%", Passed: false},
		{Label: "Code quality errors", Operator: "<=", Value: "0", Threshold: "0", Passed: true},
		{Label: "Code quality warnings", Operator: "<=", Value: "2", Threshold: "5", Passed: true},
		{Label: "Architecture violations", Operator: "<=", Value: "2", Threshold: "5", Passed: true},
		{Label: "Architecture resolved", Operator: ">=", Value: "3", Threshold: "1", Passed: true},
		{Label: "New code coverage", Operator: ">=", Value: "85.3%", Threshold: "80.0%", Passed: true},
	}, gate.Conditions)
	assert.True(t, finder.withRulings)
	assert.Equal(t, []latestverdicts.ProjectCommit{commit}, finder.commits)
}

func TestVerdictOfGivesARulingWithoutNumbersOneRowWithItsDetail(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: "p-1", CommitSHA: "sha"}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{
		commit: {Outcome: "fail", Rulings: []latestverdicts.Ruling{
			{Subtype: "tests", Passed: false, Detail: "tests failed"},
			{Subtype: "license", Passed: false, Detail: "forbidden licenses: dep (GPL-3.0)"},
			{Subtype: "code_quality", Passed: true},
		}},
	}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, "p-1", "sha")

	require.NoError(t, err)
	assert.Equal(t, []get.GateCondition{
		{Label: "Tests", Value: "tests failed", Passed: false},
		{Label: "License", Value: "forbidden licenses: dep (GPL-3.0)", Passed: false},
		{Label: "Code quality", Passed: true},
	}, gate.Conditions)
}

func TestVerdictOfIsPassedWhenTheOutcomeIsPass(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: "p-1", CommitSHA: "sha"}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{commit: {Outcome: "pass"}}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, "p-1", "sha")

	require.NoError(t, err)
	require.NotNil(t, gate)
	assert.True(t, gate.Passed)
	assert.Empty(t, gate.Conditions)
}

func TestVerdictOfHasNoGateResultWithoutCaseFileOrJudgment(t *testing.T) {
	commit := latestverdicts.ProjectCommit{ProjectID: "p-1", CommitSHA: "sha"}
	finder := &fakeFinder{verdicts: map[latestverdicts.ProjectCommit]latestverdicts.Verdict{commit: {}}}

	gate, err := newResolver(finder).VerdictOf(context.Background(), testTenant, "p-1", "sha")
	require.NoError(t, err)
	assert.Nil(t, gate)

	gate, err = newResolver(&fakeFinder{}).VerdictOf(context.Background(), testTenant, "p-2", "sha")
	require.NoError(t, err)
	assert.Nil(t, gate)
}

func TestVerdictOfReportsAFailure(t *testing.T) {
	cause := errors.New("down")

	_, err := newResolver(&fakeFinder{err: cause}).VerdictOf(context.Background(), testTenant, "p", "sha")

	require.ErrorIs(t, err, cause)
}
