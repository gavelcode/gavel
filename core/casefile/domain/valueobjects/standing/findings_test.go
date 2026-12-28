package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

const overwritten = "changed"

type bySubtype = map[evidence.Subtype][]string

func quality(fingerprints ...string) standing.Standing {
	return standing.New(casefiletest.FindingsOf(bySubtype{evidence.SubtypeCodeQuality: fingerprints}), standing.UnknownViolations(), standing.Unmeasured())
}

func filing(filed bySubtype) standing.Standing {
	return standing.New(casefiletest.FindingsOf(filed), standing.UnknownViolations(), standing.Unmeasured())
}

func TestKnownFindingsFilesEachFingerprintUnderItsSubtype(t *testing.T) {
	findings, err := standing.KnownFindings(bySubtype{
		evidence.SubtypeCodeQuality: {"q2", "q1"},
		evidence.SubtypeSAST:        {"s1"},
	})

	require.NoError(t, err)
	assert.True(t, findings.IsKnown())
	assert.Equal(t, []string{"q1", "q2", "s1"}, findings.Fingerprints())
	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1"}}, findings.BySubtype())
}

func TestKnownFindingsKnowsASubtypeSubmittedWithoutFindings(t *testing.T) {
	findings, err := standing.KnownFindings(bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil})

	require.NoError(t, err)
	assert.True(t, findings.Knows(evidence.SubtypeSAST))
	assert.True(t, findings.Knows(evidence.SubtypeCodeQuality))
	assert.False(t, findings.Knows(evidence.SubtypeSecrets))
	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}, findings.BySubtype())
}

func TestKnownFindingsWithoutASubtypeIsUnknown(t *testing.T) {
	for _, given := range []bySubtype{nil, {}} {
		findings, err := standing.KnownFindings(given)

		require.NoError(t, err)
		assert.False(t, findings.IsKnown())
		assert.Equal(t, standing.UnknownFindings(), findings)
		assert.Empty(t, findings.Fingerprints())
		assert.Empty(t, findings.BySubtype())
	}
}

func TestKnownFindingsRejectsASubtypeThatIsNotFindingBased(t *testing.T) {
	for _, subtype := range []evidence.Subtype{evidence.SubtypeArchitecture, evidence.SubtypeCoverage, evidence.SubtypeToolExecution} {
		_, err := standing.KnownFindings(bySubtype{evidence.SubtypeCodeQuality: {"q1"}, subtype: nil})

		require.ErrorIs(t, err, standing.ErrInvalidStanding)
		assert.Equal(t, failure.Validation, failure.Of(err))
	}
}

func TestKnownFindingsKeepsAFingerprintUnderTheFirstSubtypeInAlphabeticalOrder(t *testing.T) {
	for range 20 {
		findings := casefiletest.FindingsOf(bySubtype{
			evidence.SubtypeSAST:        {"shared", "s1"},
			evidence.SubtypeCodeQuality: {"shared"},
			evidence.SubtypeSecrets:     {"shared"},
		})

		assert.Equal(t, bySubtype{
			evidence.SubtypeCodeQuality: {"shared"},
			evidence.SubtypeSAST:        {"s1"},
			evidence.SubtypeSecrets:     nil,
		}, findings.BySubtype())
	}
}

func TestKnownFindingsDropsBlankFingerprintsButKnowsTheSubtype(t *testing.T) {
	findings := casefiletest.FindingsOf(bySubtype{evidence.SubtypeCodeQuality: {" ", "a", ""}, evidence.SubtypeSAST: {""}})

	assert.Equal(t, []string{"a"}, findings.Fingerprints())
	assert.True(t, findings.Knows(evidence.SubtypeSAST))
}

func TestKnownFindingsDoesNotShareWhatItWasGiven(t *testing.T) {
	given := bySubtype{evidence.SubtypeCodeQuality: {"a", "b"}}
	findings := casefiletest.FindingsOf(given)

	given[evidence.SubtypeCodeQuality][0] = overwritten
	given[evidence.SubtypeSAST] = []string{"s"}

	assert.Equal(t, []string{"a", "b"}, findings.Fingerprints())
	assert.False(t, findings.Knows(evidence.SubtypeSAST))
}

func TestFindingsDoNotShareWhatTheyReturn(t *testing.T) {
	findings := casefiletest.FindingsOf(bySubtype{evidence.SubtypeCodeQuality: {"a"}})

	findings.Fingerprints()[0] = overwritten
	copied := findings.BySubtype()
	copied[evidence.SubtypeCodeQuality][0] = overwritten
	copied[evidence.SubtypeSAST] = []string{"s"}

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"a"}}, findings.BySubtype())
}

func TestKeepingUnknownOfAFindingsOnlyRunReplacesTheSubtypesItSubmittedAndKeepsTheOthers(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	run := quality("q2")

	kept := run.KeepingUnknownOf(previous)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q2"}, evidence.SubtypeSAST: {"s1"}}, kept.Findings().BySubtype())
}

func TestKeepingUnknownOfAnEmptySubtypeSubmittedClearsItAndKeepsItKnown(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	run := filing(bySubtype{evidence.SubtypeSAST: nil})

	kept := run.KeepingUnknownOf(previous)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}, kept.Findings().BySubtype())
}

func TestKeepingUnknownOfDoesNotMakeKnownASubtypeNobodyAnalysed(t *testing.T) {
	kept := quality("q1").KeepingUnknownOf(standing.Standing{})

	assert.True(t, kept.Findings().Knows(evidence.SubtypeCodeQuality))
	assert.False(t, kept.Findings().Knows(evidence.SubtypeSAST))
}

func TestKeepingUnknownOfMovesAnEntryTheRunSawUnderAnotherSubtype(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeSAST: {"moved", "s1"}})
	run := quality("moved")

	kept := run.KeepingUnknownOf(previous)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"moved"}, evidence.SubtypeSAST: {"s1"}}, kept.Findings().BySubtype())
}

func TestKeepingUnknownOfAnIncompleteRunAddsToEverySubtypeAndRemovesNothing(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	run := filing(bySubtype{evidence.SubtypeCodeQuality: {"q2"}, evidence.SubtypeSAST: nil}).OfAnIncompleteAnalysis()

	kept := run.KeepingUnknownOf(previous)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1"}}, kept.Findings().BySubtype())
}

func TestKeepingUnknownOfAnIncompleteRunMovesWhatItSawUnderAnotherSubtype(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeSAST: {"moved"}})
	run := quality("moved").OfAnIncompleteAnalysis()

	kept := run.KeepingUnknownOf(previous)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"moved"}, evidence.SubtypeSAST: nil}, kept.Findings().BySubtype())
}

func TestRetainingOnlyLeavesTheSubtypesTheRunDidNotSubmitUntouched(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1"}})
	run := quality("q1")

	kept := previous.RetainingOnly(run)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}, kept.Findings().BySubtype())
}

func TestRetainingOnlyRemovesWhatASubmittedSubtypeNoLongerHas(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}})
	run := filing(bySubtype{evidence.SubtypeSAST: nil})

	kept := previous.RetainingOnly(run)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}, kept.Findings().BySubtype())
}

func TestRetainingOnlyMovesAnEntryTheRunSawUnderAnotherSubtype(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeSAST: {"moved", "s1"}})
	run := quality("moved")

	kept := previous.RetainingOnly(run)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"moved"}, evidence.SubtypeSAST: {"s1"}}, kept.Findings().BySubtype())
}

func TestRetainingOnlyNeverAddsWhatTheRunFoundThePreviousDidNotHave(t *testing.T) {
	previous := quality("q1")
	run := filing(bySubtype{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1"}})

	kept := previous.RetainingOnly(run)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q1"}}, kept.Findings().BySubtype())
}

func TestSpokenAboutByKeepsOnlyWhatTheRunSubmittedOrSaw(t *testing.T) {
	previous := filing(bySubtype{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1", "s2"}, evidence.SubtypeSecrets: {"k1"}})
	run := filing(bySubtype{evidence.SubtypeCodeQuality: {"q1", "s2"}})

	answered := previous.SpokenAboutBy(run)

	assert.Equal(t, bySubtype{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s2"}, evidence.SubtypeSecrets: nil}, answered.Findings().BySubtype())
}

func TestSpokenAboutByARunWithoutFindingsKeepsNothing(t *testing.T) {
	previous := quality("q1")

	answered := previous.SpokenAboutBy(standing.Standing{})

	assert.Empty(t, answered.Fingerprints())
}
