package declaredproject_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
)

func kindsOf(rules []declaredproject.GateRule) []declaredproject.GateKind {
	kinds := make([]declaredproject.GateKind, 0, len(rules))
	for _, rule := range rules {
		kinds = append(kinds, rule.Kind())
	}
	return kinds
}

func TestStarterGate_AnalyzerWithoutArchtestAsksForNoErrorsAndSixtyPercentCoverage(t *testing.T) {
	gate := declaredproject.StarterGate(map[string][]string{"go": {"golangci-lint"}})

	assert.Equal(t, []declaredproject.GateKind{declaredproject.KindFindings, declaredproject.KindCoverage}, kindsOf(gate))
	require.NotNil(t, gate[0].MaxError())
	assert.Equal(t, 0, *gate[0].MaxError())
	require.NotNil(t, gate[1].Min())
	assert.InDelta(t, 60.0, *gate[1].Min(), 0)
}

func TestStarterGate_ArchtestAloneAsksForNoViolationsAndNoFindings(t *testing.T) {
	gate := declaredproject.StarterGate(map[string][]string{"go": {"archtest"}})

	assert.Equal(t, []declaredproject.GateKind{declaredproject.KindCoverage, declaredproject.KindArchitectureViolations}, kindsOf(gate))
	require.NotNil(t, gate[1].Max())
	assert.Equal(t, 0, *gate[1].Max())
}

func TestStarterGate_BothKindsOfToolGiveFindingsCoverageThenViolations(t *testing.T) {
	gate := declaredproject.StarterGate(map[string][]string{
		"go":   {"golangci-lint", "archtest"},
		"java": {"archtest"},
	})

	assert.Equal(t, []declaredproject.GateKind{
		declaredproject.KindFindings,
		declaredproject.KindCoverage,
		declaredproject.KindArchitectureViolations,
	}, kindsOf(gate))
}

func TestStarterGate_WithoutToolsAsksOnlyForCoverage(t *testing.T) {
	assert.Equal(t, []declaredproject.GateKind{declaredproject.KindCoverage}, kindsOf(declaredproject.StarterGate(nil)))
}
