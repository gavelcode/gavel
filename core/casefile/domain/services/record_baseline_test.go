package services_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type scriptedBaselines struct {
	*casefiletest.Baselines
	saveFailsOn map[string]error
	findFailsOn map[string]error
}

func newScriptedBaselines() *scriptedBaselines {
	return &scriptedBaselines{
		Baselines:   casefiletest.NewBaselines(),
		saveFailsOn: map[string]error{},
		findFailsOn: map[string]error{},
	}
}

func (scripted *scriptedBaselines) Save(ctx context.Context, toSave baseline.Baseline) error {
	if err := scripted.saveFailsOn[toSave.Branch().String()]; err != nil {
		return err
	}
	if err := scripted.Baselines.Save(ctx, toSave); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func (scripted *scriptedBaselines) FindByBranch(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) (baseline.Baseline, error) {
	if err := scripted.findFailsOn[branch.String()]; err != nil {
		return baseline.Baseline{}, err
	}
	found, err := scripted.Baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("find: %w", err)
	}
	return found, nil
}

func passed(t *testing.T) verdict.Result {
	t.Helper()
	result, err := verdict.Compose(nil, time.Now())
	require.NoError(t, err)
	return result
}

func failed(t *testing.T) verdict.Result {
	t.Helper()
	result, err := verdict.Compose([]verdict.Ruling{verdict.NewRuling(evidence.SubtypeCodeQuality, false, "new findings")}, time.Now())
	require.NoError(t, err)
	return result
}

func incomplete(t *testing.T) verdict.Result {
	t.Helper()
	result, err := verdict.Compose([]verdict.Ruling{verdict.NewRuling(evidence.SubtypeToolExecution, false, "tool failed")}, time.Now())
	require.NoError(t, err)
	return result
}

func measuring(fingerprints ...string) standing.Standing {
	return standing.New(standing.KnownFindings(fingerprints), standing.UnknownViolations(), standing.Unmeasured())
}

func record(t *testing.T, repository *scriptedBaselines, branch string, judged verdict.Result, current, reference standing.Standing) (casefilevo.BaselineRecording, error) {
	t.Helper()
	recording, err := services.RecordBaseline(context.Background(), repository, testTenant, testProject, casefiletest.Branch(t, branch), casefiletest.Branch(t, "main"), time.Time{}, judged, current, reference)
	if err != nil {
		return recording, fmt.Errorf("record: %w", err)
	}
	return recording, nil
}

func recordAt(t *testing.T, repository *scriptedBaselines, branch string, startedAt time.Time, judged verdict.Result, current standing.Standing) {
	t.Helper()
	_, err := services.RecordBaseline(context.Background(), repository, testTenant, testProject, casefiletest.Branch(t, branch), casefiletest.Branch(t, "main"), startedAt, judged, current, standing.Standing{})
	require.NoError(t, err)
}

func TestRecordBaselineDoesNotGoBackInTimeWhenAnEarlierRunIsJudgedLater(t *testing.T) {
	repository := newScriptedBaselines()
	earlier := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
	casefiletest.SeedBaseline(t, repository, testTenant, testProject, "main", measuring("x"))

	recordAt(t, repository, "main", earlier.Add(time.Hour), passed(t), measuring())
	recordAt(t, repository, "main", earlier, passed(t), measuring("x"))

	stored := casefiletest.LoadBaseline(t, repository, testTenant, testProject, "main")
	assert.Empty(t, stored.Standing().Fingerprints())
}

func TestRecordBaselineRecordsNothingWhenTheAnalysisDidNotComplete(t *testing.T) {
	repository := newScriptedBaselines()

	recording, err := record(t, repository, "main", incomplete(t), measuring("fp-1"), standing.Standing{})

	require.NoError(t, err)
	assert.False(t, recording.OwnBranchSeeded())
	assert.Zero(t, repository.SaveAttempts["main"])
	assert.False(t, casefiletest.HasBaseline(t, repository, testTenant, testProject, "main"))
}

func TestRecordBaselineAppliesAPassingVerdictToTheExistingBaseline(t *testing.T) {
	repository := newScriptedBaselines()
	casefiletest.SeedBaseline(t, repository, testTenant, testProject, "main", measuring("fp-old"))

	recording, err := record(t, repository, "main", passed(t), measuring("fp-new"), standing.Standing{})

	require.NoError(t, err)
	assert.False(t, recording.OwnBranchSeeded())
	stored := casefiletest.LoadBaseline(t, repository, testTenant, testProject, "main")
	assert.Equal(t, []string{"fp-new"}, stored.Standing().Fingerprints())
}

func TestRecordBaselineRatchetsTheExistingBaselineWhenTheVerdictFails(t *testing.T) {
	repository := newScriptedBaselines()
	casefiletest.SeedBaseline(t, repository, testTenant, testProject, "main", measuring("fp-1", "fp-2"))

	_, err := record(t, repository, "main", failed(t), measuring("fp-2", "fp-3"), standing.Standing{})

	require.NoError(t, err)
	stored := casefiletest.LoadBaseline(t, repository, testTenant, testProject, "main")
	assert.Equal(t, []string{"fp-2"}, stored.Standing().Fingerprints())
}

func TestRecordBaselineSeedsABranchWithoutOneWhateverTheVerdict(t *testing.T) {
	for name, judged := range map[string]func(*testing.T) verdict.Result{"pass": passed, "fail": failed} {
		t.Run(name, func(t *testing.T) {
			repository := newScriptedBaselines()

			recording, err := record(t, repository, "main", judged(t), measuring("fp-1"), standing.Standing{})

			require.NoError(t, err)
			assert.True(t, recording.OwnBranchSeeded())
			stored := casefiletest.LoadBaseline(t, repository, testTenant, testProject, "main")
			assert.Equal(t, []string{"fp-1"}, stored.Standing().Fingerprints())
		})
	}
}

func TestRecordBaselineSeedKeepsFromTheReferenceWhatTheRunDidNotMeasure(t *testing.T) {
	repository := newScriptedBaselines()
	reference := standing.New(standing.KnownFindings([]string{"fp-ref"}), casefiletest.Violations([]string{"arch-ref"}), casefiletest.Measured(t, 80))

	_, err := record(t, repository, "main", passed(t), measuring("fp-1"), reference)

	require.NoError(t, err)
	stored := casefiletest.LoadBaseline(t, repository, testTenant, testProject, "main").Standing()
	assert.Equal(t, []string{"fp-1"}, stored.Fingerprints())
	assert.True(t, stored.Violations().IsKnown())
	assert.Equal(t, []string{"arch-ref"}, stored.Violations().IDs())
	percent, measured := stored.Coverage().Percent()
	assert.True(t, measured)
	assert.InDelta(t, 80.0, percent, 0.001)
}

func TestRecordBaselineSeedsTheDefaultBranchOnTheFirstRunOfAnotherBranch(t *testing.T) {
	repository := newScriptedBaselines()

	recording, err := record(t, repository, "feature", failed(t), measuring("fp-1"), standing.Standing{})

	require.NoError(t, err)
	assert.True(t, recording.OwnBranchSeeded())
	assert.True(t, recording.DefaultBranchSeeded())
	require.NoError(t, recording.DefaultBranchFailure())
	stored := casefiletest.LoadBaseline(t, repository, testTenant, testProject, "main")
	assert.Equal(t, []string{"fp-1"}, stored.Standing().Fingerprints())
}

func TestRecordBaselineLeavesAnExistingDefaultBranchBaselineAlone(t *testing.T) {
	repository := newScriptedBaselines()
	casefiletest.SeedBaseline(t, repository, testTenant, testProject, "main", measuring("fp-main"))

	recording, err := record(t, repository, "feature", passed(t), measuring("fp-1"), standing.Standing{})

	require.NoError(t, err)
	assert.True(t, recording.OwnBranchSeeded())
	assert.False(t, recording.DefaultBranchSeeded())
	stored := casefiletest.LoadBaseline(t, repository, testTenant, testProject, "main")
	assert.Equal(t, []string{"fp-main"}, stored.Standing().Fingerprints())
}

func TestRecordBaselineDoesNotSeedTheDefaultBranchTwiceWhenRunningOnIt(t *testing.T) {
	repository := newScriptedBaselines()

	recording, err := record(t, repository, "main", passed(t), measuring("fp-1"), standing.Standing{})

	require.NoError(t, err)
	assert.False(t, recording.DefaultBranchSeeded())
	assert.Equal(t, 1, repository.SaveAttempts["main"])
}

func TestRecordBaselineSeedsTheDefaultBranchOnlyOnTheFirstRunOfTheBranch(t *testing.T) {
	repository := newScriptedBaselines()
	casefiletest.SeedBaseline(t, repository, testTenant, testProject, "feature", measuring("fp-old"))

	recording, err := record(t, repository, "feature", passed(t), measuring("fp-1"), standing.Standing{})

	require.NoError(t, err)
	assert.False(t, recording.OwnBranchSeeded())
	assert.False(t, casefiletest.HasBaseline(t, repository, testTenant, testProject, "main"))
}

func TestRecordBaselineReportsAConcurrentChangeWhileSeedingTheBranch(t *testing.T) {
	repository := newScriptedBaselines()
	repository.ConflictsOn["feature"] = 1

	_, err := record(t, repository, "feature", passed(t), measuring("fp-1"), standing.Standing{})

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	assert.False(t, casefiletest.HasBaseline(t, repository, testTenant, testProject, "main"), "the default branch is not seeded when the branch was not")
}

func TestRecordBaselineReportsAConcurrentChangeWhileApplyingTheVerdict(t *testing.T) {
	repository := newScriptedBaselines()
	casefiletest.SeedBaseline(t, repository, testTenant, testProject, "main", measuring("fp-old"))
	repository.ConflictsOn["main"] = 1

	_, err := record(t, repository, "main", passed(t), measuring("fp-new"), standing.Standing{})

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
}

func TestRecordBaselineReturnsAFailureToLoadTheBranchBaseline(t *testing.T) {
	repository := newScriptedBaselines()
	repository.findFailsOn["feature"] = errors.New("db down")

	_, err := record(t, repository, "feature", passed(t), measuring("fp-1"), standing.Standing{})

	require.ErrorIs(t, err, repository.findFailsOn["feature"])
	assert.NotErrorIs(t, err, baseline.ErrConcurrentUpdate)
}

func TestRecordBaselineReturnsAFailureToSaveTheBranchBaseline(t *testing.T) {
	repository := newScriptedBaselines()
	repository.saveFailsOn["feature"] = errors.New("disk full")

	_, err := record(t, repository, "feature", passed(t), measuring("fp-1"), standing.Standing{})

	require.ErrorIs(t, err, repository.saveFailsOn["feature"])
}

func TestRecordBaselineTreatsAConcurrentSeedOfTheDefaultBranchAsNoError(t *testing.T) {
	repository := newScriptedBaselines()
	repository.ConflictsOn["main"] = 1

	recording, err := record(t, repository, "feature", passed(t), measuring("fp-1"), standing.Standing{})

	require.NoError(t, err)
	assert.True(t, recording.OwnBranchSeeded())
	assert.False(t, recording.DefaultBranchSeeded())
	require.NoError(t, recording.DefaultBranchFailure())
}

func TestRecordBaselineReportsTheOwnSeedWhenTheDefaultBranchFailsToSave(t *testing.T) {
	repository := newScriptedBaselines()
	repository.saveFailsOn["main"] = errors.New("disk full")

	recording, err := record(t, repository, "feature", passed(t), measuring("fp-1"), standing.Standing{})

	require.NoError(t, err)
	assert.True(t, recording.OwnBranchSeeded())
	assert.False(t, recording.DefaultBranchSeeded())
	require.ErrorIs(t, recording.DefaultBranchFailure(), repository.saveFailsOn["main"])
}

func TestRecordBaselineReportsTheOwnSeedWhenTheDefaultBranchFailsToLoad(t *testing.T) {
	repository := newScriptedBaselines()
	repository.findFailsOn["main"] = errors.New("db down")

	recording, err := record(t, repository, "feature", passed(t), measuring("fp-1"), standing.Standing{})

	require.NoError(t, err)
	assert.True(t, recording.OwnBranchSeeded())
	require.ErrorIs(t, recording.DefaultBranchFailure(), repository.findFailsOn["main"])
}

func TestRecordBaselineSeedKeepsTheFindingsOfTheReferenceWhenTheRunSubmittedNone(t *testing.T) {
	repository := newScriptedBaselines()
	reference := standing.New(standing.KnownFindings([]string{"fp-ref"}), standing.UnknownViolations(), standing.Unmeasured())
	current := standing.New(standing.UnknownFindings(), casefiletest.Violations([]string{"arch-1"}), standing.Unmeasured())

	_, err := record(t, repository, "feature", passed(t), current, reference)

	require.NoError(t, err)
	stored := casefiletest.LoadBaseline(t, repository, testTenant, testProject, "feature").Standing()
	assert.True(t, stored.Findings().IsKnown())
	assert.Equal(t, []string{"fp-ref"}, stored.Fingerprints())
}
