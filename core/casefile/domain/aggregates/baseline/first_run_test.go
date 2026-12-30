package baseline_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

var firstRunPlace = time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC)

func TestAFirstRunOnTheDefaultBranchStartsOnlyTheBaselineOfThatBranch(t *testing.T) {
	observed := snap([]string{"fp-1"}, []string{"arch-1"}, coverageOf(t, 80))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "main"), branchOf(t, "main"), offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), standing.Standing{})

	require.NoError(t, err)
	own := started.Own()
	assert.Equal(t, branchOf(t, "main"), own.Branch())
	assert.Equal(t, observed, own.Standing())
	assert.Equal(t, firstRunPlace, own.StandsFor())
	_, startsTheDefault := started.Default()
	assert.False(t, startsTheDefault)
}

func TestAFirstRunOnAnotherBranchAlsoStartsTheBaselineOfTheDefaultBranch(t *testing.T) {
	observed := snap([]string{"fp-1"}, nil, standing.Unmeasured())

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "main"), offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), standing.Standing{})

	require.NoError(t, err)
	own := started.Own()
	assert.Equal(t, branchOf(t, "feature"), own.Branch())
	defaultBranch, startsTheDefault := started.Default()
	require.True(t, startsTheDefault)
	assert.Equal(t, branchOf(t, "main"), defaultBranch.Branch())
	assert.Equal(t, own.Standing(), defaultBranch.Standing())
	assert.True(t, defaultBranch.TenantID().Equal(testTenant))
	assert.True(t, defaultBranch.ProjectID().Equal(testProject))
}

func TestAFirstRunKeepsWhatTheReferenceKnewWhereItObservedNothing(t *testing.T) {
	observed := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	reference := snap([]string{"fp-ref"}, []string{"arch-ref"}, coverageOf(t, 70))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "main"), offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), reference)

	require.NoError(t, err)
	assert.Equal(t, observed.KeepingUnknownOf(reference), started.Own().Standing())
}

func TestAFirstRunOverAReferenceAcceptsNothingNewWhenARuleWasNotEvaluated(t *testing.T) {
	observed := snap([]string{"fp-ref", "fp-new"}, []string{"arch-ref", "arch-new"}, coverageOf(t, 90))
	reference := snap([]string{"fp-ref", "fp-fixed"}, []string{"arch-ref"}, coverageOf(t, 70))
	judged, err := verdict.Compose([]verdict.Ruling{verdict.NotEvaluated(evidence.SubtypeCoverage)}, firstRunPlace)
	require.NoError(t, err)

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "main"), offer.Of(judged, observed, firstRunPlace), reference)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-ref"}, started.Own().Standing().Fingerprints())
	assert.Equal(t, []string{"arch-ref"}, started.Own().Standing().ViolationIDs())
}

func TestAFirstRunWithoutAReferenceSeedsWhateverTheVerdict(t *testing.T) {
	observed := snap([]string{"fp-1"}, []string{"arch-1"}, coverageOf(t, 90))
	judged, err := verdict.Compose([]verdict.Ruling{verdict.NotEvaluated(evidence.SubtypeCoverage)}, firstRunPlace)
	require.NoError(t, err)

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "main"), branchOf(t, "main"), offer.Of(judged, observed, firstRunPlace), standing.Standing{})

	require.NoError(t, err)
	assert.Equal(t, observed, started.Own().Standing())
}

func TestAFirstRunPrefersWhatItObservedToWhatTheReferenceKnew(t *testing.T) {
	observed := snap([]string{"fp-1"}, []string{"arch-1"}, coverageOf(t, 90))
	reference := snap([]string{"fp-ref"}, []string{"arch-ref"}, coverageOf(t, 70))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "main"), branchOf(t, "main"), offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), reference)

	require.NoError(t, err)
	assert.Equal(t, observed, started.Own().Standing())
}

func TestAFirstRunNeedsATenantAProjectAndBothBranches(t *testing.T) {
	observed := snap([]string{"fp-1"}, nil, standing.Unmeasured())
	main := branchOf(t, "main")

	_, err := baseline.OfFirstRun(testTenant, testProject, main, main, offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), standing.Standing{})
	require.NoError(t, err)

	for name, run := range map[string]func() error{
		"no own branch": func() error {
			_, err := baseline.OfFirstRun(testTenant, testProject, casefilevo.Branch{}, main, offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), standing.Standing{})
			if err != nil {
				return fmt.Errorf("first run: %w", err)
			}
			return nil
		},
		"no default branch": func() error {
			_, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), casefilevo.Branch{}, offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), standing.Standing{})
			if err != nil {
				return fmt.Errorf("first run: %w", err)
			}
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, run(), baseline.ErrInvalidBaseline)
		})
	}
}

func outcomeOf(t *testing.T, name string) verdict.Result {
	t.Helper()
	var rulings []verdict.Ruling
	if name == "pass" {
		rulings = []verdict.Ruling{verdict.NewRuling(evidence.SubtypeCodeQuality, true, ""), verdict.NewRuling(evidence.SubtypeArchitecture, true, "")}
	}
	result, err := verdict.ReconstituteResult(name, rulings, firstRunPlace)
	require.NoError(t, err)
	return result
}

func TestTheDefaultBranchBaselineAFeatureRunStartsStandsForNoCommit(t *testing.T) {
	observed := snap([]string{"fp-feature"}, nil, standing.Unmeasured())

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "main"), offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), standing.Standing{})

	require.NoError(t, err)
	defaultBranch, startsTheDefault := started.Default()
	require.True(t, startsTheDefault)
	assert.True(t, defaultBranch.StandsFor().IsZero())
	assert.Equal(t, firstRunPlace, started.Own().StandsFor(), "the baseline of the branch itself stands for the commit it saw")
}

func TestARunOfTheDefaultBranchSeenBeforeTheFeatureCommitReplacesTheBaselineTheFeatureStarted(t *testing.T) {
	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "main"), offer.Of(outcomeOf(t, "pass"), snap([]string{"fp-feature"}, nil, standing.Unmeasured()), firstRunPlace), standing.Standing{})
	require.NoError(t, err)
	defaultBranch, startsTheDefault := started.Default()
	require.True(t, startsTheDefault)

	defaultBranch.ApplyVerdict(offer.Of(outcomeOf(t, "pass"), snap([]string{"fp-main"}, nil, standing.Unmeasured()), firstRunPlace.Add(-time.Hour)))

	assert.Equal(t, []string{"fp-main"}, defaultBranch.Standing().Fingerprints())
}

func TestAFirstRunThatFailedStartsFromTheReferenceAndNotFromWhatItRefused(t *testing.T) {
	observed := snap([]string{"fp-kept", "fp-refused"}, []string{"arch-kept", "arch-refused"}, coverageOf(t, 60))
	reference := snap([]string{"fp-kept", "fp-gone"}, []string{"arch-kept"}, coverageOf(t, 70))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "release"), branchOf(t, "main"), offer.Of(outcomeOf(t, "fail"), observed, firstRunPlace), reference)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-kept"}, started.Own().Standing().Fingerprints())
	assert.Equal(t, []string{"arch-kept"}, started.Own().Standing().ViolationIDs())
	percent, measured := started.Own().Standing().Coverage().Percent()
	assert.True(t, measured)
	assert.InDelta(t, 70, percent, 0.001)
}

func TestAFirstRunThatPassedStartsFromWhatItSawKeepingWhatItDoesNotKnowOfTheReference(t *testing.T) {
	observed := standing.New(casefiletest.KnownFindings([]string{"fp-new"}), standing.UnknownViolations(), standing.Unmeasured())
	reference := snap([]string{"fp-old"}, []string{"arch-ref"}, coverageOf(t, 70))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "release"), branchOf(t, "main"), offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), reference)

	require.NoError(t, err)
	assert.Equal(t, observed.KeepingUnknownOf(reference), started.Own().Standing())
	assert.Equal(t, []string{"fp-new"}, started.Own().Standing().Fingerprints())
	assert.Equal(t, []string{"arch-ref"}, started.Own().Standing().ViolationIDs())
}

func TestAFirstRunThatFailedWithoutReferenceStartsFromWhatItSaw(t *testing.T) {
	observed := snap([]string{"fp-1", "fp-2"}, []string{"arch-1"}, coverageOf(t, 50))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "main"), branchOf(t, "main"), offer.Of(outcomeOf(t, "fail"), observed, firstRunPlace), standing.Standing{})

	require.NoError(t, err)
	assert.Equal(t, observed, started.Own().Standing())
}

func TestAFirstRunThatFailedKeepsAReferenceThatTheRunCouldNotRatchet(t *testing.T) {
	observed := snap([]string{"fp-1"}, nil, coverageOf(t, 50)).OfAnIncompleteAnalysis()
	reference := snap([]string{"fp-1", "fp-2"}, []string{"arch-ref"}, coverageOf(t, 70))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "release"), branchOf(t, "main"), offer.Of(outcomeOf(t, "fail"), observed, firstRunPlace), reference)

	require.NoError(t, err)
	assert.Equal(t, reference, started.Own().Standing())
}

func TestAFirstRunOnAnotherBranchOverAReferenceLeavesTheDefaultBranchToItsReference(t *testing.T) {
	observed := snap([]string{"fp-a", "fp-refused"}, nil, standing.Unmeasured())
	reference := snap([]string{"fp-a", "fp-b"}, nil, standing.Unmeasured())

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "trunk"), offer.Of(outcomeOf(t, "pass"), observed, firstRunPlace), reference)

	require.NoError(t, err)
	_, startsTheDefault := started.Default()
	assert.False(t, startsTheDefault, "a branch that was not the first to be seen does not decide what the default branch accepts")
	assert.Equal(t, []string{"fp-a", "fp-refused"}, started.Own().Standing().Fingerprints())
}
