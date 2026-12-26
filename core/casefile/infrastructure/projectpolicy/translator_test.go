package projectpolicy_test

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/shared/application/apperr"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type world struct {
	repo       *projectmemory.ProjectRepository
	translator *projectpolicy.Translator
}

func newWorld() world {
	repo := projectmemory.NewProjectRepository()
	return world{repo: repo, translator: projectpolicy.NewTranslator(getpolicy.NewHandler(repo))}
}

func (w world) seed(t *testing.T, policy gatepolicy.Policy) aggregates.Project {
	t.Helper()
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "svc-"+uuid.NewString()), projecttest.Name(t, "svc"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	project.EnforceGate(policy, time.Now().UTC())
	project.ClearEvents()
	require.NoError(t, w.repo.Save(context.Background(), project))
	return project
}

func (w world) policyFor(t *testing.T, policy gatepolicy.Policy) (judgingpolicy.Policy, error) {
	t.Helper()
	project := w.seed(t, policy)
	judging, err := w.translator.ForProject(context.Background(), testTenant, project.ID())
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("for project: %w", err)
	}
	return judging, nil
}

func policyOf(t *testing.T, subtype, strategy string, opts ...gatepolicy.RuleOption) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return policy
}

func TestNewTranslatorPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { projectpolicy.NewTranslator(nil) })
}

func TestForProjectCarriesDefaultBranch(t *testing.T) {
	policy, err := newWorld().policyFor(t, gatepolicy.Policy{})

	require.NoError(t, err)
	assert.Equal(t, "main", policy.DefaultBranch().String())
}

func TestForProjectUnknownProjectIsNotFound(t *testing.T) {
	_, err := newWorld().translator.ForProject(context.Background(), testTenant, projectvo.NewProjectID(uuid.New()))

	require.Error(t, err)
	assert.Equal(t, apperr.NotFound, apperr.Of(err))
}

func TestForProjectOfAnotherTenantIsNotFound(t *testing.T) {
	world := newWorld()
	project := world.seed(t, gatepolicy.Policy{})

	_, err := world.translator.ForProject(context.Background(), tenant.NewTenantID(uuid.New()), project.ID())

	require.Error(t, err)
	assert.Equal(t, apperr.NotFound, apperr.Of(err))
}

func TestForProjectBuildsStrategyPerRule(t *testing.T) {
	forbidden, err := qualitygate.NewForbiddenList([]string{"GPL-3.0"})
	require.NoError(t, err)
	countBySeverity, err := qualitygate.NewCountBySeverity(1, 2, 3)
	require.NoError(t, err)
	minPercentage, err := qualitygate.NewMinPercentage(90)
	require.NoError(t, err)
	maxViolations, err := qualitygate.NewMaxViolations(4)
	require.NoError(t, err)
	minNewCode, err := qualitygate.NewMinNewCodeCoverage(75.5)
	require.NoError(t, err)

	tests := []struct {
		name     string
		policy   gatepolicy.Policy
		subtype  evidence.Subtype
		expected qualitygate.Strategy
	}{
		{name: "zero tolerance", subtype: evidence.SubtypeCodeQuality, expected: qualitygate.NewZeroTolerance(),
			policy: policyOf(t, "code_quality", gatepolicy.StrategyZeroTolerance)},
		{name: "count by severity", subtype: evidence.SubtypeCodeQuality, expected: countBySeverity,
			policy: policyOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1),
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 2),
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 3))},
		{name: "min percentage", subtype: evidence.SubtypeCoverage, expected: minPercentage,
			policy: policyOf(t, "coverage", gatepolicy.StrategyMinPercentage,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90))},
		{name: "forbidden list", subtype: evidence.SubtypeLicense, expected: forbidden,
			policy: policyOf(t, "license", gatepolicy.StrategyForbiddenList,
				gatepolicy.WithForbidden([]string{"GPL-3.0"}))},
		{name: "max violations", subtype: evidence.SubtypeArchitecture, expected: maxViolations,
			policy: policyOf(t, "architecture", gatepolicy.StrategyMaxViolations,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 4))},
		{name: "min new code coverage", subtype: evidence.SubtypeNewCodeCoverage, expected: minNewCode,
			policy: policyOf(t, "new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 75.5))},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			policy, err := newWorld().policyFor(t, tcase.policy)

			require.NoError(t, err)
			rule, ok := ruleOf(policy.Gate(), tcase.subtype)
			require.True(t, ok)
			assert.Equal(t, tcase.expected, rule.Strategy())
		})
	}
}

func TestForProjectEmptyPolicyYieldsEmptyGate(t *testing.T) {
	policy, err := newWorld().policyFor(t, gatepolicy.Policy{})

	require.NoError(t, err)
	assert.Empty(t, policy.Gate().Rules())
}

func TestForProjectAppliesRuleOptions(t *testing.T) {
	source := policyOf(t, "coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80),
		gatepolicy.WithMinDelta(-0.5))
	findings := policyOf(t, "sast", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(3))

	policy, err := newWorld().policyFor(t, source)
	require.NoError(t, err)
	rule, found := ruleOf(policy.Gate(), evidence.SubtypeCoverage)
	require.True(t, found)
	require.NotNil(t, rule.MinDelta())
	assert.InDelta(t, -0.5, *rule.MinDelta(), 0)
	assert.Nil(t, rule.MinResolved())

	policy, err = newWorld().policyFor(t, findings)
	require.NoError(t, err)
	rule, found = ruleOf(policy.Gate(), evidence.SubtypeSAST)
	require.True(t, found)
	require.NotNil(t, rule.MinResolved())
	assert.Equal(t, 3, *rule.MinResolved())
}

func TestForProjectCountBySeverityTreatsAbsentThresholdsAsZero(t *testing.T) {
	source := policyOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 5))
	expected, err := qualitygate.NewCountBySeverity(0, 5, 0)
	require.NoError(t, err)

	policy, err := newWorld().policyFor(t, source)

	require.NoError(t, err)
	rule, _ := ruleOf(policy.Gate(), evidence.SubtypeCodeQuality)
	assert.Equal(t, expected, rule.Strategy())
}

func TestForProjectAcceptsEveryPolicyTheProjectAccepts(t *testing.T) {
	subjects := []string{
		"code_quality", "complexity", "sast", "secrets", "malware", "dast", "sca",
		"license", "coverage", "new_code_coverage", "architecture", "tool_execution", "tests",
	}
	strategies := []string{
		gatepolicy.StrategyZeroTolerance, gatepolicy.StrategyCountBySeverity, gatepolicy.StrategyMinPercentage,
		gatepolicy.StrategyForbiddenList, gatepolicy.StrategyMaxViolations, gatepolicy.StrategyMinNewCodeCoverage,
	}
	variants := map[string][]gatepolicy.RuleOption{
		"no options":        nil,
		"maxError zero":     {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0)},
		"maxError max":      {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, math.MaxInt32)},
		"maxWarning zero":   {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 0)},
		"maxWarning max":    {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, math.MaxInt32)},
		"maxNote zero":      {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 0)},
		"maxNote max":       {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, math.MaxInt32)},
		"all severities":    {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1), gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 2), gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 3)},
		"min zero":          {gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 0)},
		"min hundred":       {gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 100)},
		"max zero":          {gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 0)},
		"max large":         {gatepolicy.WithThreshold(gatepolicy.ThresholdMax, math.MaxInt32)},
		"forbidden one":     {gatepolicy.WithForbidden([]string{"GPL-3.0"})},
		"minResolved zero":  {gatepolicy.WithMinResolved(0)},
		"minDelta negative": {gatepolicy.WithMinDelta(-1.5)},
	}

	world := newWorld()
	accepted := 0
	for _, subject := range subjects {
		for _, strategy := range strategies {
			for name, opts := range variants {
				rule, err := gatepolicy.NewRule(subject, strategy, opts...)
				if err != nil {
					continue
				}
				source, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
				if err != nil {
					continue
				}
				accepted++

				_, err = world.policyFor(t, source)

				require.NoError(t, err, "subject=%s strategy=%s variant=%s", subject, strategy, name)
			}
		}
	}
	assert.Positive(t, accepted)
}

func TestEveryBranchNameTheProjectAcceptsIsOneTheCasefileAccepts(t *testing.T) {
	names := []struct {
		name           string
		projectAccepts bool
	}{
		{"main", true},
		{"release/1.0", true},
		{"feature/año-1.2_x", true},
		{"feature/🚀-launch", true},
		{"fix/日本語", true},
		{"a.b/c.d", true},
		{"v1.2.3", true},
		{"user/jorge+topic", true},
		{"main\u200b", false},
		{"\ufeffmain", false},
		{"ma\u0085in", false},
		{"main\u202e", false},
		{"main\u200e", false},
		{"ma\u00adin", false},
		{"main\u2028", false},
		{"main\u2029", false},
		{"main\ue000", false},
		{"main\x00", false},
		{"main\n", false},
		{"main\x7f", false},
		{"my branch", false},
		{"", false},
	}
	for _, each := range names {
		t.Run(fmt.Sprintf("%q", each.name), func(t *testing.T) {
			_, projectErr := projectvo.NewBranch(each.name)
			_, casefileErr := casefilevo.NewBranch(each.name)

			if each.projectAccepts {
				require.NoError(t, projectErr)
			} else {
				require.ErrorIs(t, projectErr, projectvo.ErrInvalidProject)
			}
			if projectErr == nil {
				require.NoError(t, casefileErr, "the project accepts a branch the casefile refuses")
			}
		})
	}
}

func ruleOf(gate qualitygate.Gate, subtype evidence.Subtype) (qualitygate.Rule, bool) {
	for _, rule := range gate.Rules() {
		if rule.Subtype() == subtype {
			return rule, true
		}
	}
	return qualitygate.Rule{}, false
}

func TestForProjectCarriesTheBranchesTheProjectFollowedBeforeInOrder(t *testing.T) {
	world := newWorld()
	project := world.seed(t, gatepolicy.Policy{})
	stored, err := world.repo.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	for _, name := range []string{"trunk", "dev", "release"} {
		branch, err := projectvo.NewBranch(name)
		require.NoError(t, err)
		_, err = stored.FollowDefaultBranch(branch, time.Now().UTC())
		require.NoError(t, err)
	}
	require.NoError(t, world.repo.Save(context.Background(), stored))

	policy, err := world.translator.ForProject(context.Background(), testTenant, project.ID())

	require.NoError(t, err)
	reference := make([]string, 0, len(policy.ReferenceBranches()))
	for _, branch := range policy.ReferenceBranches() {
		reference = append(reference, branch.String())
	}
	assert.Equal(t, []string{"release", "dev", "trunk", "main"}, reference)
}
