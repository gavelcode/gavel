package qualitygate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type shown struct {
	name     string
	operator verdict.Operator
	measured float64
	limit    float64
	unit     verdict.Unit
	passed   bool
}

func shownOf(conditions []verdict.Condition) []shown {
	out := make([]shown, 0, len(conditions))
	for _, condition := range conditions {
		out = append(out, shown{condition.Name(), condition.Operator(), condition.Measured(), condition.Limit(), condition.Unit(), condition.Passed()})
	}
	return out
}

func TestMinPercentageOutcomeCarriesTheCoverageItMeasured(t *testing.T) {
	strategy, err := qualitygate.NewMinPercentage(90)
	require.NoError(t, err)
	failing, err := coverage.NewContent(100, 88, nil)
	require.NoError(t, err)
	passing, err := coverage.NewContent(100, 95, nil)
	require.NoError(t, err)

	assert.Equal(t, []shown{{"coverage", verdict.OperatorAtLeast, 88, 90, verdict.UnitPercent, false}}, shownOf(strategy.Evaluate(failing).Conditions()))
	assert.Equal(t, []shown{{"coverage", verdict.OperatorAtLeast, 95, 90, verdict.UnitPercent, true}}, shownOf(strategy.Evaluate(passing).Conditions()))
}

func TestMinNewCodeCoverageOutcomeCarriesThePercentOfTheNewCode(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)
	content, err := coverage.NewPatchContent(5, 10)
	require.NoError(t, err)
	empty, err := coverage.NewPatchContent(0, 0)
	require.NoError(t, err)

	assert.Equal(t, []shown{{"new code coverage", verdict.OperatorAtLeast, 50, 80, verdict.UnitPercent, false}}, shownOf(strategy.Evaluate(content).Conditions()))
	assert.Empty(t, strategy.Evaluate(empty).Conditions())
}

func TestZeroToleranceOutcomeCarriesTheNumberOfFindings(t *testing.T) {
	strategy := qualitygate.NewZeroTolerance()

	failing := strategy.Evaluate(buildFindingsContent(t, buildFindings(t, 3, finding.SeverityNote)))
	passing := strategy.Evaluate(buildFindingsContent(t, nil))

	assert.Equal(t, []shown{{"findings", verdict.OperatorAtMost, 3, 0, verdict.UnitCount, false}}, shownOf(failing.Conditions()))
	assert.Equal(t, []shown{{"findings", verdict.OperatorAtMost, 0, 0, verdict.UnitCount, true}}, shownOf(passing.Conditions()))
}

func TestCountBySeverityOutcomeCarriesOneConditionPerSeverity(t *testing.T) {
	strategy, err := qualitygate.NewCountBySeverity(0, 2, 5)
	require.NoError(t, err)
	findings := append(buildFindings(t, 3, finding.SeverityWarning), buildFindings(t, 1, finding.SeverityNote)...)
	findings = distinctFindings(t, findings)

	failing := strategy.Evaluate(buildFindingsContent(t, findings))

	assert.Equal(t, []shown{
		{"errors", verdict.OperatorAtMost, 0, 0, verdict.UnitCount, true},
		{"warnings", verdict.OperatorAtMost, 3, 2, verdict.UnitCount, false},
		{"notes", verdict.OperatorAtMost, 0, 5, verdict.UnitCount, true},
	}, shownOf(failing.Conditions()))
	assert.Equal(t, "3 warnings (max 2)", failing.Detail())
}

func TestMaxViolationsOutcomeCarriesTheNumberOfViolations(t *testing.T) {
	strategy, err := qualitygate.NewMaxViolations(1)
	require.NoError(t, err)

	assert.Equal(t, []shown{{"violations", verdict.OperatorAtMost, 2, 1, verdict.UnitCount, false}}, shownOf(strategy.Evaluate(buildArchContent(t, 2)).Conditions()))
	assert.Equal(t, []shown{{"violations", verdict.OperatorAtMost, 0, 1, verdict.UnitCount, true}}, shownOf(strategy.Evaluate(buildArchContent(t, 0)).Conditions()))
}

func TestForbiddenListOutcomeHasNoNumbers(t *testing.T) {
	strategy, err := qualitygate.NewForbiddenList([]string{"GPL-3.0"})
	require.NoError(t, err)
	content, err := license.NewContent(buildDeps(t, "GPL-3.0"))
	require.NoError(t, err)

	assert.Empty(t, strategy.Evaluate(content).Conditions())
}

func TestAnOutcomeOfContentItDoesNotJudgeHasNoConditions(t *testing.T) {
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, nil)
	require.NoError(t, err)
	strategy, err := qualitygate.NewMinPercentage(10)
	require.NoError(t, err)

	assert.Empty(t, strategy.Evaluate(content).Conditions())
}

func distinctFindings(t *testing.T, findings []finding.Finding) []finding.Finding {
	t.Helper()
	seen := make(map[string]bool)
	out := make([]finding.Finding, 0, len(findings))
	for _, found := range findings {
		if seen[found.ID().Value()] {
			continue
		}
		seen[found.ID().Value()] = true
		out = append(out, found)
	}
	return out
}
