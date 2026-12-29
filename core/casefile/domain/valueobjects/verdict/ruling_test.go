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

func TestRulingFailedForWhatIsNewOnlyWhenWhatItCountsIsOverItsLimit(t *testing.T) {
	newFindings := verdict.AtMost("findings", 2, 0, verdict.UnitCount)
	resolved := verdict.AtLeast(verdict.ConditionResolved, 0, 3, verdict.UnitCount)
	withinLimit := verdict.AtMost("findings", 0, 0, verdict.UnitCount)

	tests := []struct {
		name   string
		ruling verdict.Ruling
		want   bool
	}{
		{"the count of new findings is over its limit", verdict.NewRuling(evidence.SubtypeCodeQuality, false, "2 findings", newFindings), true},
		{"only the resolved minimum was not met", verdict.NewRuling(evidence.SubtypeCodeQuality, false, "resolved 0 (min 3)", withinLimit, resolved), false},
		{"both were not met", verdict.NewRuling(evidence.SubtypeCodeQuality, false, "", newFindings, resolved), true},
		{"there was no evidence", verdict.NewRuling(evidence.SubtypeCodeQuality, false, "no code_quality evidence was submitted"), false},
		{"it passed", verdict.NewRuling(evidence.SubtypeCodeQuality, true, "", withinLimit), false},
		{"coverage does not count what is new", verdict.NewRuling(evidence.SubtypeCoverage, false, "", verdict.AtLeast("coverage", 50, 80, verdict.UnitPercent)), false},
	}
	for _, each := range tests {
		t.Run(each.name, func(t *testing.T) {
			assert.Equal(t, each.want, each.ruling.FailedForWhatIsNew())
		})
	}
}
