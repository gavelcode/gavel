package console_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/console"
)

func printBaselineStatus(writer io.Writer, baselines []judgeworkspace.PreparedBaseline) error {
	if err := console.NewProgress(nil, writer, io.Discard, console.Mode{}, false).BaselinesPrepared(baselines); err != nil {
		return fmt.Errorf("baselines prepared: %w", err)
	}
	return nil
}

func TestProgress_BaselineStatus_WithPreviousBaseline(t *testing.T) {
	var buf bytes.Buffer
	baselines := []judgeworkspace.PreparedBaseline{
		{Project: "core", Fingerprints: 42, ArchViolations: 3, HasPrevious: true, Source: "local"},
	}

	err := printBaselineStatus(&buf, baselines)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core")
	assert.Contains(t, buf.String(), "baseline")
}

func TestProgress_BaselineStatus_WhatTheBaselineDoesNotKnowIsNotZero(t *testing.T) {
	var buf bytes.Buffer
	baselines := []judgeworkspace.PreparedBaseline{
		{Project: "core", Fingerprints: 12, FingerprintsKnown: true, HasPrevious: true, Source: "server"},
		{Project: "web", ArchViolations: 3, ArchViolationsKnown: true, HasPrevious: true, Source: "server"},
	}

	err := printBaselineStatus(&buf, baselines)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core: baseline (server): 12 fingerprints, architecture unknown")
	assert.Contains(t, buf.String(), "web: baseline (server): findings unknown, 3 arch violations")
	assert.NotContains(t, buf.String(), "0 arch violations")
	assert.NotContains(t, buf.String(), "0 fingerprints")
}

func TestProgress_BaselineStatus_NoPreviousBaseline(t *testing.T) {
	var buf bytes.Buffer
	baselines := []judgeworkspace.PreparedBaseline{{Project: "core", HasPrevious: false}}

	err := printBaselineStatus(&buf, baselines)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core")
	assert.Contains(t, buf.String(), "no previous baseline")
}

func TestProgress_BaselineStatus_EmptyBaselines(t *testing.T) {
	var buf bytes.Buffer

	err := printBaselineStatus(&buf, nil)

	require.NoError(t, err)
	assert.Empty(t, buf.String())
}

func TestProgress_BaselineStatus_WriteErrorWithPrevious(t *testing.T) {
	baselines := []judgeworkspace.PreparedBaseline{
		{Project: "core", HasPrevious: true, Source: "local", Fingerprints: 5, ArchViolations: 2},
	}

	err := printBaselineStatus(failWriter{}, baselines)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestProgress_BaselineStatus_WriteErrorNoPrevious(t *testing.T) {
	baselines := []judgeworkspace.PreparedBaseline{{Project: "core", HasPrevious: false}}

	err := printBaselineStatus(failWriter{}, baselines)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func preparedWithOneBaseline() []judgeworkspace.PreparedBaseline {
	return []judgeworkspace.PreparedBaseline{{Project: "core", HasPrevious: true, Source: "local"}}
}

func TestProgress_AStructureIssueIsWrittenAsAListItem(t *testing.T) {
	var out bytes.Buffer

	err := console.NewProgress(nil, &out, io.Discard, console.Mode{}, false).StructureIssue("missing .bazelrc")

	require.NoError(t, err)
	assert.Contains(t, out.String(), "missing .bazelrc")
}

func TestProgress_AStructureIssueOfAJSONRunGoesToStderrAndStdoutStaysClean(t *testing.T) {
	var out, stderr bytes.Buffer

	err := console.NewProgress(nil, &out, &stderr, console.Mode{JSON: true}, false).StructureIssue("missing .bazelrc")

	require.NoError(t, err)
	assert.Empty(t, out.String())
	assert.Contains(t, stderr.String(), "missing .bazelrc")
}

func TestProgress_AStructureIssueOfAJSONRunThatCannotBeWrittenFailsTheRun(t *testing.T) {
	err := console.NewProgress(nil, io.Discard, failWriter{}, console.Mode{JSON: true}, false).StructureIssue("missing file")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestProgress_AStructureIssueThatCannotBeWrittenFailsTheRun(t *testing.T) {
	err := console.NewProgress(nil, failWriter{}, io.Discard, console.Mode{}, false).StructureIssue("missing file")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestProgress_AProjectStartedThatCannotBeWrittenFailsTheRun(t *testing.T) {
	err := console.NewProgress(nil, failWriter{}, io.Discard, console.Mode{}, false).ProjectStarted("core", 1, 1)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestProgress_JSONOutputWritesNothingAboutTheProgress(t *testing.T) {
	var out bytes.Buffer
	progress := console.NewProgress(nil, &out, io.Discard, console.Mode{JSON: true}, false)

	require.NoError(t, progress.Started())
	require.NoError(t, progress.ProjectStarted("core", 1, 2))

	assert.Empty(t, out.String())
}

func TestProgress_TheBaselineStatusIsNotWrittenForAnAbsoluteRun(t *testing.T) {
	var out bytes.Buffer

	err := console.NewProgress(nil, &out, io.Discard, console.Mode{Absolute: true}, false).BaselinesPrepared(preparedWithOneBaseline())

	require.NoError(t, err)
	assert.Empty(t, out.String())
}

func TestProgress_ACheckoutWithoutABranchIsWarnedOnStderrWithWhatToDo(t *testing.T) {
	var stderr bytes.Buffer

	err := console.NewProgress(nil, io.Discard, &stderr, console.Mode{}, false).CheckoutWithoutBranch(judgeworkspace.BranchMissingSentWithPullRequest)

	require.NoError(t, err)
	assert.Equal(t, "warning: the checkout has no branch, so the run counts for the pull request but not for the state nor the baseline of a branch; pass --branch\n", stderr.String())
}

func TestProgress_ACheckoutWithoutABranchSaysNothingOfAPullRequestThatIsNotFiled(t *testing.T) {
	var stderr bytes.Buffer

	err := console.NewProgress(nil, io.Discard, &stderr, console.Mode{}, false).CheckoutWithoutBranch(judgeworkspace.BranchMissingSent)

	require.NoError(t, err)
	assert.Equal(t, "warning: the checkout has no branch, so the run counts for neither the state nor the baseline of a branch; pass --branch\n", stderr.String())
	assert.NotContains(t, stderr.String(), "pull request")
}

func TestProgress_ACheckoutWithoutABranchOfARunJudgedHereSaysNothingOfTheBaseline(t *testing.T) {
	var stderr bytes.Buffer

	err := console.NewProgress(nil, io.Discard, &stderr, console.Mode{}, false).CheckoutWithoutBranch(judgeworkspace.BranchMissingJudgedHere)

	require.NoError(t, err)
	assert.Equal(t, "warning: the checkout has no branch, so the result does not say which branch it is of; pass --branch\n", stderr.String())
}

func TestProgress_TheNoticesAreLoggedAsWarningsWithTheirAttributes(t *testing.T) {
	var logs bytes.Buffer
	progress := console.NewProgress(slog.New(slog.NewTextHandler(&logs, nil)), io.Discard, io.Discard, console.Mode{}, false)

	progress.DefaultBranchDiffers(context.Background(), "backend", judgeworkspace.DefaultBranchDifference{ProjectKey: "my-service", Server: "master", Declared: "main"})

	assert.Contains(t, logs.String(), `project=backend server=master gavel.yaml=main "change it with"="PUT /api/v1/projects/my-service/default-branch"`)
}

func TestProgress_AWarningThatCannotBeWrittenSaysSo(t *testing.T) {
	err := console.NewProgress(nil, io.Discard, failWriter{}, console.Mode{}, false).CheckoutWithoutBranch(judgeworkspace.BranchMissingSent)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write warning: ")
}

func TestProgress_WorkingWithoutATerminalIsSilent(t *testing.T) {
	var out bytes.Buffer

	finished := console.NewProgress(nil, &out, io.Discard, console.Mode{}, false).Working(judgeworkspace.StepCollectingEvidence)
	finished()

	assert.Empty(t, out.String())
}

func TestProgress_WorkingOnATerminalStopsWhenFinished(t *testing.T) {
	finished := console.NewProgress(nil, io.Discard, io.Discard, console.Mode{}, true).Working(judgeworkspace.StepEvaluatingGate)

	assert.NotPanics(t, finished)
}
