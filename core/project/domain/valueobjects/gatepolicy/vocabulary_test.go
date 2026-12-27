package gatepolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func TestStrategiesListsEveryStrategyARuleAccepts(t *testing.T) {
	assert.ElementsMatch(t, []string{
		gatepolicy.StrategyZeroTolerance, gatepolicy.StrategyCountBySeverity, gatepolicy.StrategyMinPercentage,
		gatepolicy.StrategyForbiddenList, gatepolicy.StrategyMaxViolations, gatepolicy.StrategyMinNewCodeCoverage,
	}, (gatepolicy.Vocabulary{}).Strategies())
}

func TestStrategiesIsACopy(t *testing.T) {
	const overwritten = "changed"

	(gatepolicy.Vocabulary{}).Strategies()[0] = overwritten

	assert.NotContains(t, (gatepolicy.Vocabulary{}).Strategies(), overwritten)
}
