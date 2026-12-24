package qualitygate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
)

func TestAStrategyFailsOnEvidenceOfAnotherKindAndSaysSo(t *testing.T) {
	countBySeverity, err := qualitygate.NewCountBySeverity(0, 0, 0)
	require.NoError(t, err)
	forbidden, err := qualitygate.NewForbiddenList([]string{"GPL-3.0"})
	require.NoError(t, err)
	maxViolations, err := qualitygate.NewMaxViolations(0)
	require.NoError(t, err)
	minNewCode, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)
	minPercentage, err := qualitygate.NewMinPercentage(80)
	require.NoError(t, err)
	totals, err := coverage.NewContent(100, 80, nil)
	require.NoError(t, err)
	none, err := architecture.NewContent(nil)
	require.NoError(t, err)
	noFindings, err := finding.NewContent(evidence.SubtypeCodeQuality, nil)
	require.NoError(t, err)
	noDependencies, err := license.NewContent(nil)
	require.NoError(t, err)

	cases := []struct {
		name     string
		strategy qualitygate.Strategy
		content  evidence.Content
		subtype  string
	}{
		{"count by severity", countBySeverity, totals, "coverage"},
		{"zero tolerance", qualitygate.NewZeroTolerance(), totals, "coverage"},
		{"forbidden list", forbidden, noFindings, "code_quality"},
		{"max violations", maxViolations, noFindings, "code_quality"},
		{"min new code coverage", minNewCode, totals, "coverage"},
		{"min percentage", minPercentage, none, "architecture"},
		{"min percentage on licenses", minPercentage, noDependencies, "license"},
	}

	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			outcome := each.strategy.Evaluate(each.content)

			assert.False(t, outcome.Passed())
			assert.Contains(t, outcome.Detail(), each.subtype)
			assert.Contains(t, outcome.Detail(), "cannot be judged by this rule")
		})
	}
}
