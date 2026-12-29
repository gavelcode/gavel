package projectgate_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectgate"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var _ preparegate.ProjectGates = (*projectgate.Gates)(nil)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func ptr[T any](value T) *T { return &value }

type world struct {
	repo    *projectmemory.ProjectRepository
	gates   *projectgate.Gates
	project projectagg.Project
}

func newWorld(t *testing.T) world {
	t.Helper()
	repo := projectmemory.NewProjectRepository()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "core"), projecttest.Name(t, "core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	declared, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{declared})
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, policy, time.Now().UTC())
	project.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), project))
	return world{repo: repo, gates: projectgate.New(updatequalitygate.NewHandler(repo)), project: project}
}

func (w world) policy(t *testing.T) []getpolicy.GateRule {
	t.Helper()
	published, err := getpolicy.NewHandler(projectmemory.NewPolicyFinder(w.repo)).Execute(context.Background(), mustQuery(t, w.project.ID().String()))
	require.NoError(t, err)
	return published.GateRules
}

func mustQuery(t *testing.T, projectID string) getpolicy.Query {
	t.Helper()
	query, err := getpolicy.NewQuery(testTenant.String(), projectID)
	require.NoError(t, err)
	return query
}

func samplePerStrategy() map[string]sendtoserver.GateRule {
	return map[string]sendtoserver.GateRule{
		gatepolicy.StrategyCountBySeverity:    {Subtype: "code_quality", Strategy: gatepolicy.StrategyCountBySeverity, Thresholds: map[string]float64{"maxError": 2, "maxWarning": 5, "maxNote": 7}, MinResolved: ptr(3)},
		gatepolicy.StrategyMinPercentage:      {Subtype: "coverage", Strategy: gatepolicy.StrategyMinPercentage, Thresholds: map[string]float64{"min": 85.5}, MinDelta: ptr(-1.5)},
		gatepolicy.StrategyForbiddenList:      {Subtype: "license", Strategy: gatepolicy.StrategyForbiddenList, Forbidden: []string{"GPL-3.0"}},
		gatepolicy.StrategyMaxViolations:      {Subtype: "architecture", Strategy: gatepolicy.StrategyMaxViolations, Thresholds: map[string]float64{"max": 4}},
		gatepolicy.StrategyMinNewCodeCoverage: {Subtype: "new_code_coverage", Strategy: gatepolicy.StrategyMinNewCodeCoverage, Thresholds: map[string]float64{"min": 70}},
		gatepolicy.StrategyZeroTolerance:      {Subtype: "secrets", Strategy: gatepolicy.StrategyZeroTolerance},
	}
}

func TestEnforceReplacesTheGateOfTheProjectWithARuleOfEveryStrategy(t *testing.T) {
	world := newWorld(t)
	samples := samplePerStrategy()
	var gate sendtoserver.Gate
	for _, strategy := range (gatepolicy.Vocabulary{}).Strategies() {
		sample, known := samples[strategy]
		require.True(t, known, "a strategy was added to the gate: add a sample of it here and teach Enforce to build it")
		gate.Rules = append(gate.Rules, sample)
	}

	err := world.gates.Enforce(context.Background(), testTenant, world.project.ID(), gate)

	require.NoError(t, err)
	got := world.policy(t)
	require.Len(t, got, len(gate.Rules))
	for index, rule := range gate.Rules {
		assert.Equal(t, rule.Subtype, got[index].Subtype)
		assert.Equal(t, rule.Strategy, got[index].Strategy)
		assert.Equal(t, rule.MinResolved, got[index].MinResolved)
		assert.Equal(t, rule.MinDelta, got[index].MinDelta)
		assert.Equal(t, rule.Forbidden, got[index].Forbidden)
		for name, value := range rule.Thresholds {
			assert.InDelta(t, value, got[index].Thresholds[name], 0.0001, "%s %s", rule.Subtype, name)
		}
	}
}

func TestEnforceRefusesARuleTheProjectCannotBuild(t *testing.T) {
	world := newWorld(t)
	gate := sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "coverage", Strategy: "percentile_of_lines"}}}

	err := world.gates.Enforce(context.Background(), testTenant, world.project.ID(), gate)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "percentile_of_lines")
	assert.Equal(t, "zero_tolerance", world.policy(t)[0].Strategy, "the gate of the project is left as it was")
}

func TestEnforceRefusesALimitOfACountThatIsNotWhole(t *testing.T) {
	for name, rule := range map[string]sendtoserver.GateRule{
		"count by severity": {Subtype: "code_quality", Strategy: gatepolicy.StrategyCountBySeverity, Thresholds: map[string]float64{"maxError": 1.5, "maxWarning": 2, "maxNote": 3}},
		"max violations":    {Subtype: "architecture", Strategy: gatepolicy.StrategyMaxViolations, Thresholds: map[string]float64{"max": 2.5}},
	} {
		t.Run(name, func(t *testing.T) {
			world := newWorld(t)

			err := world.gates.Enforce(context.Background(), testTenant, world.project.ID(), sendtoserver.Gate{Rules: []sendtoserver.GateRule{rule}})

			require.Error(t, err)
			assert.Contains(t, err.Error(), "whole number")
			assert.Equal(t, "zero_tolerance", world.policy(t)[0].Strategy)
		})
	}
}

func TestEnforceRefusesACountBySeverityWithALimitMissing(t *testing.T) {
	world := newWorld(t)
	rule := sendtoserver.GateRule{Subtype: "code_quality", Strategy: gatepolicy.StrategyCountBySeverity, Thresholds: map[string]float64{"maxError": 1, "maxWarning": 2}}

	err := world.gates.Enforce(context.Background(), testTenant, world.project.ID(), sendtoserver.Gate{Rules: []sendtoserver.GateRule{rule}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "max_note")
}

func TestEnforceOnAProjectThatDoesNotExistFails(t *testing.T) {
	world := newWorld(t)

	err := world.gates.Enforce(context.Background(), testTenant, projectvo.NewProjectID(uuid.New()), sendtoserver.Gate{})

	require.Error(t, err)
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { projectgate.New(nil) })
}
