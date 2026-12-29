package projectpolicy

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/getpolicy"
)

func TestAStoredCountBySeverityWithALimitMissingIsRefused(t *testing.T) {
	_, err := gateFromRules([]getpolicy.GateRule{{
		Subtype:    "code_quality",
		Strategy:   getpolicy.StrategyCountBySeverity,
		Thresholds: map[string]float64{getpolicy.ThresholdMaxError: 1, getpolicy.ThresholdMaxWarning: 2},
	}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), getpolicy.ThresholdMaxNote)
}

func TestAStoredLimitThatIsNotWholeIsRefused(t *testing.T) {
	_, err := gateFromRules([]getpolicy.GateRule{{
		Subtype:    "code_quality",
		Strategy:   getpolicy.StrategyCountBySeverity,
		Thresholds: map[string]float64{getpolicy.ThresholdMaxError: 1.5, getpolicy.ThresholdMaxWarning: 2, getpolicy.ThresholdMaxNote: 3},
	}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "whole number")
}
