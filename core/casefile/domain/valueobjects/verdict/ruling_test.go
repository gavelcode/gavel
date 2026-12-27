package verdict_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func TestNewRuling(t *testing.T) {
	tests := []struct {
		name    string
		subtype evidence.Subtype
		passed  bool
		detail  string
	}{
		{
			name:    "passing ruling",
			subtype: evidence.SubtypeCodeQuality,
			passed:  true,
			detail:  "",
		},
		{
			name:    "failing ruling with detail",
			subtype: evidence.SubtypeSAST,
			passed:  false,
			detail:  "3 errors (max 0)",
		},
		{
			name:    "failing coverage ruling",
			subtype: evidence.SubtypeCoverage,
			passed:  false,
			detail:  "50.0% coverage (min 80.0%)",
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			ruling := verdict.NewRuling(tcase.subtype, tcase.passed, tcase.detail)

			assert.Equal(t, tcase.subtype, ruling.Subtype())
			assert.Equal(t, tcase.passed, ruling.Passed())
			assert.Equal(t, tcase.detail, ruling.Detail())
		})
	}
}

func TestARulingIsEvaluatedUnlessItWasLeftUnevaluated(t *testing.T) {
	assert.True(t, verdict.NewRuling(evidence.SubtypeCoverage, true, "").Evaluated())
	assert.True(t, verdict.NewRuling(evidence.SubtypeCoverage, false, "x").Evaluated())
}

func TestARulingNotEvaluatedStaysPassedForOlderReadersAndSaysSo(t *testing.T) {
	ruling := verdict.NotEvaluated(evidence.SubtypeCoverage)

	assert.False(t, ruling.Evaluated())
	assert.True(t, ruling.Passed())
	assert.Equal(t, evidence.SubtypeCoverage, ruling.Subtype())
	assert.Empty(t, ruling.Detail())
}

func TestALeftIncompleteRulingKeepsItsPassAndSaysWhy(t *testing.T) {
	passed := verdict.NewRuling(evidence.SubtypeCoverage, true, "80% (min 70%)")

	left := passed.LeftIncomplete("coverage change not compared")

	assert.True(t, left.Passed())
	assert.Equal(t, verdict.StateIncomplete, left.State())
	assert.Equal(t, "80% (min 70%); coverage change not compared", left.Detail())
}

func TestAFailedRulingStaysFailedWhenLeftIncomplete(t *testing.T) {
	failed := verdict.NewRuling(evidence.SubtypeCoverage, false, "50% (min 70%)")

	left := failed.LeftIncomplete("coverage change not compared")

	assert.Equal(t, verdict.StateFailed, left.State())
	assert.Equal(t, "50% (min 70%)", left.Detail())
}
