package verdict_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func TestComposeVerdict(t *testing.T) {
	now := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name            string
		rulings         []verdict.Ruling
		expectedOutcome string
	}{
		{
			name:            "all rulings pass yields OutcomePass",
			rulings:         []verdict.Ruling{passRuling(t, evidence.SubtypeCodeQuality)},
			expectedOutcome: "pass",
		},
		{
			name: "ruling fails yields OutcomeFail",
			rulings: []verdict.Ruling{
				failRuling(t, evidence.SubtypeCodeQuality, "5 errors (max 0)"),
			},
			expectedOutcome: "fail",
		},
		{
			name:            "empty rulings yields OutcomePass",
			rulings:         nil,
			expectedOutcome: "pass",
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			verdict, err := verdict.Compose(tcase.rulings, now)

			require.NoError(t, err)
			assert.Equal(t, tcase.expectedOutcome, verdict.Outcome().String())
			assert.Equal(t, now, verdict.EvaluatedAt())
		})
	}
}

func TestReconstituteVerdict(t *testing.T) {
	now := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)
	rulings := []verdict.Ruling{
		passRuling(t, evidence.SubtypeCodeQuality),
	}

	verdict, err := verdict.ReconstituteResult("pass", rulings, now)

	require.NoError(t, err)
	assert.Equal(t, "pass", verdict.Outcome().String())
	assert.Equal(t, now, verdict.EvaluatedAt())
	require.Len(t, verdict.Rulings(), 1)
}

func TestReconstituteVerdictInvalidOutcomeRejected(t *testing.T) {
	now := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)

	_, err := verdict.ReconstituteResult("invalid", nil, now)

	require.Error(t, err)
}

func TestComposeVerdictRejectsZeroEvaluatedAt(t *testing.T) {
	_, err := verdict.Compose(nil, time.Time{})

	require.Error(t, err, "ComposeVerdict must reject a zero evaluatedAt — matches NewCaseFile / NewEvidence invariant style")
}

func TestReconstituteVerdictRejectsZeroEvaluatedAt(t *testing.T) {
	_, err := verdict.ReconstituteResult("pass", nil, time.Time{})

	require.Error(t, err, "ReconstituteVerdict must reject a zero evaluatedAt")
}

func TestVerdictRulingsDefensiveCopy(t *testing.T) {
	now := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)
	rulings := []verdict.Ruling{
		passRuling(t, evidence.SubtypeCodeQuality),
	}

	verdict, err := verdict.Compose(rulings, now)
	require.NoError(t, err)

	returned := verdict.Rulings()
	returned[0] = failRuling(t, evidence.SubtypeSAST, "mutated")

	assert.Equal(t, evidence.SubtypeCodeQuality, verdict.Rulings()[0].Subtype())
}

func passRuling(_ *testing.T, subtype evidence.Subtype) verdict.Ruling {
	return verdict.NewRuling(subtype, true, "")
}

func failRuling(_ *testing.T, subtype evidence.Subtype, detail string) verdict.Ruling {
	return verdict.NewRuling(subtype, false, detail)
}

func TestAnalysisCompleted(t *testing.T) {
	now := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		rulings  []verdict.Ruling
		expected bool
	}{
		{"no rulings", nil, true},
		{"every ruling passes", []verdict.Ruling{passRuling(t, evidence.SubtypeToolExecution), passRuling(t, evidence.SubtypeCodeQuality)}, true},
		{"a finding rule fails", []verdict.Ruling{failRuling(t, evidence.SubtypeCodeQuality, "too many")}, true},
		{"tests fail", []verdict.Ruling{failRuling(t, evidence.SubtypeTests, "tests failed")}, true},
		{"coverage was not measured", []verdict.Ruling{failRuling(t, evidence.SubtypeCoverage, "coverage was not measured: no data")}, true},
		{"a tool failed to run", []verdict.Ruling{passRuling(t, evidence.SubtypeCodeQuality), failRuling(t, evidence.SubtypeToolExecution, "bazel: failed")}, false},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			result, err := verdict.Compose(tcase.rulings, now)
			require.NoError(t, err)

			assert.Equal(t, tcase.expected, result.AnalysisCompleted())
		})
	}
}

func TestDeclareVerdict(t *testing.T) {
	now := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)
	failed := failRuling(t, evidence.SubtypeCodeQuality, "5 errors (max 0)")
	passed := passRuling(t, evidence.SubtypeCodeQuality)

	tests := []struct {
		name     string
		outcome  verdict.Outcome
		rulings  []verdict.Ruling
		wantFail bool
	}{
		{name: "pass with passing rulings is accepted", outcome: verdict.OutcomePass, rulings: []verdict.Ruling{passed}},
		{name: "pass without rulings is accepted", outcome: verdict.OutcomePass},
		{name: "fail with a failed ruling is accepted", outcome: verdict.OutcomeFail, rulings: []verdict.Ruling{passed, failed}},
		{name: "pass with a failed ruling is rejected", outcome: verdict.OutcomePass, rulings: []verdict.Ruling{failed}, wantFail: true},
		{name: "fail without a failed ruling is rejected", outcome: verdict.OutcomeFail, rulings: []verdict.Ruling{passed}, wantFail: true},
		{name: "fail without rulings is rejected", outcome: verdict.OutcomeFail, wantFail: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			declared, err := verdict.Declare(tcase.outcome, tcase.rulings, now)

			if tcase.wantFail {
				assert.ErrorIs(t, err, verdict.ErrInvalidVerdict)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.outcome, declared.Outcome())
			assert.Equal(t, now, declared.EvaluatedAt())
			assert.Len(t, declared.Rulings(), len(tcase.rulings))
		})
	}
}

func TestDeclareVerdictRejectsZeroEvaluatedAt(t *testing.T) {
	_, err := verdict.Declare(verdict.OutcomePass, nil, time.Time{})

	assert.ErrorIs(t, err, verdict.ErrInvalidVerdict)
}

func TestReconstituteVerdictKeepsWhatWasStored(t *testing.T) {
	now := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)
	stored, err := verdict.ReconstituteResult("pass", []verdict.Ruling{failRuling(t, evidence.SubtypeCodeQuality, "legacy")}, now)

	require.NoError(t, err)
	assert.Equal(t, verdict.OutcomePass, stored.Outcome())
}
