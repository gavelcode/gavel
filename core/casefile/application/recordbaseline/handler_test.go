package recordbaseline_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewHandlerPanicsOnNilDependencies(t *testing.T) {
	world := newWorld()

	assert.Panics(t, func() { recordbaseline.NewHandler(nil, fixedPolicies{}, world.baselines) })
	assert.Panics(t, func() { recordbaseline.NewHandler(world.cases, nil, world.baselines) })
	assert.Panics(t, func() { recordbaseline.NewHandler(world.cases, fixedPolicies{}, nil) })
}

func TestNewCommandRejectsAnEmptyTenantOrCaseFile(t *testing.T) {
	_, err := recordbaseline.NewCommand("", "id")
	require.ErrorIs(t, err, recordbaseline.ErrInvalidCommand)
	_, err = recordbaseline.NewCommand(testTenant.String(), " ")
	require.ErrorIs(t, err, recordbaseline.ErrInvalidCommand)
}

func TestExecuteRefusesACaseFileThatWasNotJudged(t *testing.T) {
	world := newWorld()
	id := world.judged(t, run{findings: []string{"fp-1"}, unjudged: true})

	_, err := world.record(t, id)

	require.ErrorIs(t, err, casefileagg.ErrNotJudged)
	assert.False(t, world.has(t, "main"))
}

func TestExecuteRecordsNothingForAFreshEvaluation(t *testing.T) {
	world := newWorld()
	id := world.judged(t, run{findings: []string{"fp-1"}, fresh: true})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.False(t, world.has(t, "main"))
}

func TestExecuteRecordsNothingWhenTheAnalysisDidNotComplete(t *testing.T) {
	world := newWorld()
	id := world.judged(t, run{findings: []string{"fp-1"}, outcome: incomplete})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.False(t, world.has(t, "main"))
	assert.Zero(t, world.baselines.SaveAttempts["main"])
}

func TestExecuteLeavesTheBaselineAloneWhenTheAnalysisDidNotComplete(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-old"))
	id := world.judged(t, run{findings: []string{"fp-new"}, outcome: incomplete})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-old"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteSeedsABranchWithoutBaselineWhateverTheVerdict(t *testing.T) {
	for _, outcome := range []string{passes, fails} {
		t.Run(outcome, func(t *testing.T) {
			world := newWorld()
			id := world.judged(t, run{findings: []string{"fp-1"}, violations: []string{"layer:a:b"}, coverage: percent(85), outcome: outcome})

			result, err := world.record(t, id)

			require.NoError(t, err)
			assert.True(t, result.BaselineCreated)
			stored := world.stored(t, "main")
			assert.Equal(t, []string{"fp-1"}, stored.Fingerprints())
			assert.Equal(t, []string{"layer:a:b"}, stored.ViolationIDs())
			measured, ok := stored.Coverage().Percent()
			assert.Equal(t, outcome == passes, ok, "the coverage of a run whose tests failed is never the baseline")
			if ok {
				assert.InDelta(t, 85.0, measured, 0.001)
			}
		})
	}
}

func TestExecuteAppliesAPassingVerdictToTheExistingBaseline(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-old"))
	id := world.judged(t, run{findings: []string{"fp-new"}})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-new"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteRatchetsTheExistingBaselineWhenTheVerdictFails(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1", "fp-2"}), standing.KnownViolations([]string{"a:s:t", "gone:s:t"}), casefiletest.Measured(t, 75)))
	id := world.judged(t, run{findings: []string{"fp-2", "fp-3"}, violations: []string{"a:s:t", "new:s:t"}, coverage: percent(90), outcome: fails})

	_, err := world.record(t, id)

	require.NoError(t, err)
	stored := world.stored(t, "main")
	assert.Equal(t, []string{"fp-2"}, stored.Fingerprints(), "resolved items leave, new ones do not enter")
	assert.Equal(t, []string{"a:s:t"}, stored.ViolationIDs())
	measured, _ := stored.Coverage().Percent()
	assert.InDelta(t, 75.0, measured, 0.001, "a failing run does not raise the coverage")
}

func TestExecuteDoesNotGoBackInTimeWhenAnEarlierRunIsRecordedLater(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("x"))
	later := world.judged(t, run{startedAt: epoch.Add(time.Hour), findings: []string{}})
	earlier := world.judged(t, run{startedAt: epoch, findings: []string{"x"}})

	_, err := world.record(t, later)
	require.NoError(t, err)
	_, err = world.record(t, earlier)

	require.NoError(t, err)
	assert.Empty(t, world.stored(t, "main").Fingerprints())
}

func TestExecuteDoesNotGoBackInTimeWhenAnOldCommitIsAnalysedAgainAfterALaterOne(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("x"))
	laterCommit := world.judged(t, run{startedAt: epoch.Add(time.Hour), findings: []string{}})
	oldCommitAgain := world.judged(t, run{startedAt: epoch.Add(48 * time.Hour), seenAt: epoch, findings: []string{"x"}})

	_, err := world.record(t, laterCommit)
	require.NoError(t, err)
	_, err = world.record(t, oldCommitAgain)

	require.NoError(t, err)
	assert.Empty(t, world.stored(t, "main").Fingerprints(), "what the later commit fixed stays fixed")
}

func TestExecuteMovesTheBaselineWhenTheLatestCommitIsAnalysedAgain(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("x"))
	laterCommit := world.judged(t, run{startedAt: epoch.Add(time.Hour), findings: []string{}})
	laterCommitAgain := world.judged(t, run{startedAt: epoch.Add(72 * time.Hour), seenAt: epoch.Add(time.Hour), findings: []string{"y"}})

	_, err := world.record(t, laterCommit)
	require.NoError(t, err)
	_, err = world.record(t, laterCommitAgain)

	require.NoError(t, err)
	assert.Equal(t, []string{"y"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteCanBeRepeatedWithoutHarm(t *testing.T) {
	world := newWorld()
	id := world.judged(t, run{findings: []string{"fp-1"}, coverage: percent(80)})

	first, err := world.record(t, id)
	require.NoError(t, err)
	afterFirst := world.stored(t, "main")
	second, err := world.record(t, id)

	require.NoError(t, err)
	assert.True(t, first.BaselineCreated)
	assert.False(t, second.BaselineCreated)
	assert.Equal(t, afterFirst, world.stored(t, "main"))
}

func TestExecuteRepeatedOnAFailingRunKeepsTheRatchet(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-1", "fp-2"))
	id := world.judged(t, run{findings: []string{"fp-2", "fp-3"}, outcome: fails})

	_, err := world.record(t, id)
	require.NoError(t, err)
	_, err = world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-2"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteSeedKeepsFromTheReferenceWhatTheRunDidNotMeasure(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp-ref"}), standing.KnownViolations([]string{"arch:s:t"}), casefiletest.Measured(t, 80)))
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated, "the default branch already had a baseline")
	stored := world.stored(t, "feature")
	assert.Equal(t, []string{"fp-1"}, stored.Fingerprints())
	assert.Equal(t, []string{"arch:s:t"}, stored.ViolationIDs())
	measured, ok := stored.Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 80.0, measured, 0.001)
}

func TestExecuteSeedKeepsTheFindingsOfTheReferenceWhenTheRunSubmittedNone(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-ref"))
	id := world.judged(t, run{branch: "feature", violations: []string{"arch:s:t"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	stored := world.stored(t, "feature")
	assert.True(t, stored.Findings().IsKnown())
	assert.Equal(t, []string{"fp-ref"}, stored.Fingerprints())
}

func TestExecuteSeedsTheDefaultBranchOnTheFirstRunOfAnotherBranch(t *testing.T) {
	world := newWorld()
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}, outcome: fails})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.True(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-1"}, world.stored(t, "main").Fingerprints())
	assert.Equal(t, []string{"fp-1"}, world.stored(t, "feature").Fingerprints())
}

func TestExecuteTheFirstRunOfABranchThatFailedStartsFromTheReferenceAndNotFromWhatItRefused(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-existing"))
	id := world.judged(t, run{branch: "release", findings: []string{"fp-existing", "fp-refused"}, outcome: fails})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-existing"}, world.stored(t, "release").Fingerprints())
	assert.Equal(t, []string{"fp-existing"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteTheFirstRunOfABranchThatFailedAgainstACleanReferenceStartsClean(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring())
	id := world.judged(t, run{branch: "release", findings: []string{"fp-refused"}, outcome: fails})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Empty(t, world.stored(t, "release").Fingerprints())
	assert.True(t, world.stored(t, "release").Findings().IsKnown())
}

func TestExecuteTheFirstRunOfABranchThatPassedStartsFromWhatItSawAgainstAReference(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-existing"))
	id := world.judged(t, run{branch: "release", findings: []string{"fp-1"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-1"}, world.stored(t, "release").Fingerprints())
}

func TestExecuteTheFirstRunOfTheDefaultBranchReplacesTheBaselineAFeatureStartedEvenWhenItsCommitWasSeenEarlier(t *testing.T) {
	world := newWorld()
	feature := world.judged(t, run{branch: "feature", startedAt: epoch.Add(time.Hour), findings: []string{"fp-feature"}})
	main := world.judged(t, run{startedAt: epoch.Add(2 * time.Hour), seenAt: epoch, findings: []string{"fp-main"}})

	_, err := world.record(t, feature)
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-feature"}, world.stored(t, "main").Fingerprints())
	_, err = world.record(t, main)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-main"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteLeavesAnExistingDefaultBranchBaselineAlone(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-main"))
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-main"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteSeedsTheDefaultBranchOnlyOnTheFirstRunOfTheBranch(t *testing.T) {
	world := newWorld()
	world.seed(t, "feature", measuring("fp-old"))
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.False(t, world.has(t, "main"))
}

func TestExecuteWritesTheDefaultBranchOnceWhenRunningOnIt(t *testing.T) {
	world := newWorld()
	id := world.judged(t, run{findings: []string{"fp-1"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, 1, world.baselines.SaveAttempts["main"])
}

func TestExecuteRetriesWhenTheBaselineChangedConcurrently(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-old"))
	world.baselines.ConflictsOn["main"] = 2
	id := world.judged(t, run{findings: []string{"fp-new"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-new"}, world.stored(t, "main").Fingerprints())
	assert.Equal(t, 3, world.baselines.SaveAttempts["main"])
}

func TestExecuteGivesUpWhenTheBaselineNeverStopsChanging(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-old"))
	world.baselines.ConflictsOn["main"] = 100
	id := world.judged(t, run{findings: []string{"fp-new"}})

	_, err := world.record(t, id)

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	assert.Equal(t, []string{"fp-old"}, world.stored(t, "main").Fingerprints())
	assert.Equal(t, 20, world.baselines.SaveAttempts["main"])
}

func TestExecuteWaitsForManyRunsThatFinishAtOnce(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-old"))
	world.baselines.ConflictsOn["main"] = 12
	id := world.judged(t, run{findings: []string{"fp-new"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-new"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteStopsWaitingWhenTheContextEnds(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-old"))
	world.baselines.ConflictsOn["main"] = 100
	id := world.judged(t, run{findings: []string{"fp-new"}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd, err := recordbaseline.NewCommand(testTenant.String(), id)
	require.NoError(t, err)

	_, err = world.handler.Execute(ctx, cmd)

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, world.baselines.SaveAttempts["main"])
}

func TestExecuteReturnsAFailureToLoadTheBaselineOfTheBranch(t *testing.T) {
	world := newWorld()
	world.baselines.findFailsOn["feature"] = errors.New("db down")
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})

	_, err := world.record(t, id)

	require.ErrorIs(t, err, world.baselines.findFailsOn["feature"])
	assert.NotErrorIs(t, err, baseline.ErrConcurrentUpdate)
}

func TestExecuteReturnsAFailureToSaveTheBaselineOfTheBranch(t *testing.T) {
	world := newWorld()
	world.baselines.saveFailsOn["feature"] = errors.New("disk full")
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})

	_, err := world.record(t, id)

	require.ErrorIs(t, err, world.baselines.saveFailsOn["feature"])
}

func TestExecuteReturnsAFailureToLoadTheReferenceBaseline(t *testing.T) {
	world := newWorld()
	world.baselines.findFailsOn["main"] = errors.New("db down")
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})

	_, err := world.record(t, id)

	require.ErrorIs(t, err, world.baselines.findFailsOn["main"])
}

func TestExecuteIgnoresAConcurrentSeedOfTheDefaultBranch(t *testing.T) {
	world := newWorld()
	world.baselines.ConflictsOn["main"] = 1
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.True(t, result.BaselineCreated)
	assert.True(t, world.has(t, "feature"))
}

func TestExecuteFailsWhenTheDefaultBranchBaselineCannotBeSavedAndSavesNothingElse(t *testing.T) {
	world := newWorld()
	world.baselines.saveFailsOn["main"] = errors.New("disk full")
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})

	_, err := world.record(t, id)

	require.ErrorContains(t, err, "disk full")
	assert.False(t, world.has(t, "feature"), "the branch is not recorded while the default branch is not")
	assert.False(t, world.has(t, "main"))
}

func TestExecuteAgainCompletesTheBaselinesALostSaveLeftMissing(t *testing.T) {
	world := newWorld()
	world.baselines.saveFailsOn["main"] = errors.New("disk full")
	id := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})
	_, err := world.record(t, id)
	require.Error(t, err)
	delete(world.baselines.saveFailsOn, "main")

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.True(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-1"}, world.stored(t, "main").Fingerprints())
	assert.Equal(t, []string{"fp-1"}, world.stored(t, "feature").Fingerprints())
}

func TestExecuteAgainCompletesTheBranchWhenOnlyTheDefaultBranchWasSaved(t *testing.T) {
	world := newWorld()
	world.baselines.saveFailsOn["feature"] = errors.New("disk full")
	judged := world.judged(t, run{branch: "feature", findings: []string{"fp-1"}})
	_, err := world.record(t, judged)
	require.Error(t, err)
	require.True(t, world.has(t, "main"))
	delete(world.baselines.saveFailsOn, "feature")

	_, err = world.record(t, judged)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-1"}, world.stored(t, "feature").Fingerprints())
}

func TestExecuteWithTheCoverageByFileStoresIt(t *testing.T) {
	world := newWorld()
	files := []standing.FileCoverage{casefiletest.File(t, "a.go", []int{1, 2}, []int{3})}
	id := world.judged(t, run{findings: []string{}, coverage: percent(66)})

	_, err := world.record(t, id, recordbaseline.WithFileCoverage(files))

	require.NoError(t, err)
	stored := world.stored(t, "main").Coverage()
	require.Len(t, stored.Files(), 1)
	assert.Equal(t, "a.go", stored.Files()[0].Path())
}

func TestExecuteWithUnmeasuredCoverageKeepsTheCoverageOfTheBaseline(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp-old"}), standing.UnknownViolations(), casefiletest.Measured(t, 70)))
	id := world.judged(t, run{findings: []string{"fp-new"}, coverage: percent(0), noCoverage: casefilevo.CoverageNoData})

	_, err := world.record(t, id)

	require.NoError(t, err)
	stored := world.stored(t, "main")
	assert.Equal(t, []string{"fp-new"}, stored.Fingerprints())
	measured, ok := stored.Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 70.0, measured, 0.001)
}

func TestExecuteWithUnmeasuredCoverageSeedsAFirstBaselineWithoutIt(t *testing.T) {
	world := newWorld()
	id := world.judged(t, run{findings: []string{"fp-1"}, coverage: percent(0), noCoverage: casefilevo.CoverageNoData})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, world.stored(t, "main").Coverage().IsMeasured())
}

func TestExecuteARunOverPartOfTheProjectNeverTouchesTheBaseline(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("fp-old"))
	id := world.judged(t, run{findings: []string{"fp-new"}, partial: true})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-old"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteARunOverPartOfTheProjectSeedsNoBaseline(t *testing.T) {
	world := newWorld()
	id := world.judged(t, run{findings: []string{"fp-1"}, partial: true})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.False(t, world.has(t, "main"))
}

func TestExecuteARunWithoutCoverageEvidenceNeverWritesZeroOverTheBaseline(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp-old"}), standing.UnknownViolations(), casefiletest.Measured(t, 70)))
	id := world.judged(t, run{findings: []string{"fp-new"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	measured, ok := world.stored(t, "main").Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 70.0, measured, 0.001)
}

func TestExecuteARunWithoutFindingsEvidenceDoesNotEmptyTheFindingsOfTheBaseline(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("a", "b", "c"))
	id := world.judged(t, run{coverage: percent(90), outcome: fails})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteARunWithFindingsEvidenceAndNoFindingsResolvesTheBaseline(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", measuring("a", "b"))
	id := world.judged(t, run{findings: []string{}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.True(t, world.stored(t, "main").Findings().IsKnown())
	assert.Empty(t, world.stored(t, "main").Fingerprints())
}

func TestExecuteAnEvaluatedEmptyListOfViolationsClearsTheOnesOfTheBaseline(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"a:s:t"}), standing.Unmeasured()))
	id := world.judged(t, run{findings: []string{"fp"}, violations: []string{}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.True(t, world.stored(t, "main").Violations().IsKnown())
	assert.Empty(t, world.stored(t, "main").ViolationIDs())
}

func TestExecuteWithoutArchitectureInformationKeepsTheViolationsOfTheBaseline(t *testing.T) {
	for _, outcome := range []string{passes, fails} {
		t.Run(outcome, func(t *testing.T) {
			world := newWorld()
			world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"a:s:t"}), standing.Unmeasured()))
			id := world.judged(t, run{findings: []string{"fp"}, outcome: outcome})

			_, err := world.record(t, id)

			require.NoError(t, err)
			assert.Equal(t, []string{"a:s:t"}, world.stored(t, "main").ViolationIDs())
		})
	}
}

func TestExecuteOfARunOfOneSubtypeKeepsWhatTheBaselineHasOfTheOthers(t *testing.T) {
	for _, outcome := range []string{passes, fails} {
		world := newWorld()
		world.seed(t, "main", bySubtype(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1"}}))
		id := world.judged(t, run{findings: []string{"q1"}, outcome: outcome})

		_, err := world.record(t, id)

		require.NoError(t, err)
		assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}, world.stored(t, "main").Findings().BySubtype(), outcome)
	}
}

func TestExecuteOfARunThatSubmittedASubtypeWithoutFindingsClearsOnlyThatSubtype(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", bySubtype(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}))
	id := world.judged(t, run{findings: []string{"q1"}, sast: []string{}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}, world.stored(t, "main").Findings().BySubtype())
}

func TestExecuteTheFirstRunOfTheNewDefaultBranchStartsFromTheBaselineOfTheBranchItReplaced(t *testing.T) {
	world := newWorldFollowing("trunk", "main")
	world.seed(t, "main", measuring("fp-a", "fp-b"))
	id := world.judged(t, run{branch: "trunk", findings: []string{"fp-a", "fp-b", "fp-c"}, outcome: fails})

	result, err := world.record(t, id)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-a", "fp-b"}, world.stored(t, "trunk").Fingerprints(), "what the run refused does not become accepted")
	assert.Equal(t, []string{"fp-a", "fp-b"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteThePassingFirstRunOfTheNewDefaultBranchAcceptsWhatItSaw(t *testing.T) {
	world := newWorldFollowing("trunk", "main")
	world.seed(t, "main", measuring("fp-a", "fp-b"))
	id := world.judged(t, run{branch: "trunk", findings: []string{"fp-a"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-a"}, world.stored(t, "trunk").Fingerprints())
}

func TestExecuteAFeatureBranchJudgedBeforeTheNewDefaultBranchRanDoesNotDecideWhatItAccepts(t *testing.T) {
	world := newWorldFollowing("trunk", "main")
	world.seed(t, "main", measuring("fp-a", "fp-b"))
	feature := world.judged(t, run{branch: "feature", findings: []string{"fp-a"}})
	trunk := world.judged(t, run{branch: "trunk", findings: []string{"fp-a", "fp-b"}, outcome: fails})

	_, err := world.record(t, feature)

	require.NoError(t, err)
	assert.False(t, world.has(t, "trunk"), "the feature run did not start the baseline of the new default branch")
	_, err = world.record(t, trunk)
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-a", "fp-b"}, world.stored(t, "trunk").Fingerprints(), "b is still accepted on the new default branch")
}

func TestExecuteTakesTheReferenceFromTheFirstFormerBranchThatHasABaseline(t *testing.T) {
	world := newWorldFollowing("release", "dev", "trunk", "main")
	world.seed(t, "trunk", measuring("fp-trunk"))
	world.seed(t, "main", measuring("fp-main"))
	id := world.judged(t, run{branch: "release", findings: []string{"fp-trunk", "fp-new"}, outcome: fails})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-trunk"}, world.stored(t, "release").Fingerprints())
}

func TestExecuteAFirstRunOfABranchThatIsTheDefaultAgainUsesItsOwnBaselineNotTheFormerOnes(t *testing.T) {
	world := newWorldFollowing("main", "trunk")
	world.seed(t, "main", measuring("fp-main"))
	world.seed(t, "trunk", measuring("fp-trunk"))
	id := world.judged(t, run{branch: "main", findings: []string{"fp-main", "fp-new"}, outcome: fails})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-main"}, world.stored(t, "main").Fingerprints())
	assert.Equal(t, []string{"fp-trunk"}, world.stored(t, "trunk").Fingerprints())
}

type seenAt struct {
	fingerprint string
	file        string
}

func (world *world) judgedLookingAt(t *testing.T, pattern string, excludes []string, startedAt time.Time, seen ...seenAt) string {
	t.Helper()
	target, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	left := make([]projectvo.TargetPattern, 0, len(excludes))
	for _, exclude := range excludes {
		parsed, err := projectvo.NewTargetPattern(exclude)
		require.NoError(t, err)
		left = append(left, parsed)
	}
	scope, err := projectvo.NewScope(target, left)
	require.NoError(t, err)
	commit, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(testTenant, testProject, commit, branch, startedAt, startedAt, casefileagg.LookingAt(scope))
	require.NoError(t, err)
	found := make([]finding.Finding, 0, len(seen))
	for _, each := range seen {
		id, err := finding.NewFingerprintID(each.fingerprint)
		require.NoError(t, err)
		one, err := finding.NewFinding("tool", "rule", finding.SeverityWarning, each.file, 1, "msg", id)
		require.NoError(t, err)
		found = append(found, one)
	}
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, found)
	require.NoError(t, err)
	collected, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "tool"), content, startedAt)
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(collected, startedAt))
	gate, err := qualitygate.NewGate(nil)
	require.NoError(t, err)
	_, _, err = caseFile.Judge(gate, circumstances.New(), startedAt)
	require.NoError(t, err)
	require.NoError(t, world.cases.Save(context.Background(), caseFile))
	return caseFile.ID().String()
}

func TestExecuteKeepsTheAcceptedFindingOfAPackageBelowAnExcludedWholePackageWhenTheProjectAlsoExcludesItsTree(t *testing.T) {
	world := newWorld()
	first := world.judgedLookingAt(t, "//apps/...", []string{"//apps/legacy:all"}, epoch,
		seenAt{"sub", "apps/legacy/sub/a.go"}, seenAt{"web", "apps/web/a.go"})
	_, err := world.record(t, first)
	require.NoError(t, err)

	second := world.judgedLookingAt(t, "//apps/...", []string{"//apps/legacy:all", "//apps/legacy/sub/..."}, epoch.Add(time.Hour),
		seenAt{"web", "apps/web/a.go"})
	_, err = world.record(t, second)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"sub", "web"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteResolvesAFixedFindingWhenTheRootPackageStartsToBeExcluded(t *testing.T) {
	world := newWorld()
	first := world.judgedLookingAt(t, "//...", nil, epoch,
		seenAt{"fixed", "apps/web/fixed.go"}, seenAt{"kept", "apps/web/kept.go"})
	_, err := world.record(t, first)
	require.NoError(t, err)

	second := world.judgedLookingAt(t, "//...", []string{"//:all"}, epoch.Add(time.Hour),
		seenAt{"kept", "apps/web/kept.go"})
	_, err = world.record(t, second)

	require.NoError(t, err)
	assert.Equal(t, []string{"kept"}, world.stored(t, "main").Fingerprints())
}

func TestExecuteResolvesAFindingSeenBelowAnExcludedWholePackageWhenItGoesAway(t *testing.T) {
	world := newWorld()
	exclude := []string{"//apps/legacy:all"}
	first := world.judgedLookingAt(t, "//apps/...", exclude, epoch,
		seenAt{"legacy", "apps/legacy/src/a.ts"}, seenAt{"web", "apps/web/a.ts"})
	_, err := world.record(t, first)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"legacy", "web"}, world.stored(t, "main").Fingerprints())

	second := world.judgedLookingAt(t, "//apps/...", exclude, epoch.Add(time.Hour),
		seenAt{"web", "apps/web/a.ts"})
	_, err = world.record(t, second)

	require.NoError(t, err)
	assert.Equal(t, []string{"web"}, world.stored(t, "main").Fingerprints())
}
