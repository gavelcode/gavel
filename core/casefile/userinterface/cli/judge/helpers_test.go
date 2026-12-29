package judge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

func TestPrintBaselineStatus_WithPreviousBaseline(t *testing.T) {
	var buf bytes.Buffer
	baselines := []judgeworkspace.PreparedBaseline{
		{Project: "core", Fingerprints: 42, ArchViolations: 3, HasPrevious: true, Source: "local"},
	}

	err := printBaselineStatus(&buf, baselines)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core")
	assert.Contains(t, buf.String(), "baseline")
}

func TestPrintBaselineStatus_WhatTheBaselineDoesNotKnowIsNotZero(t *testing.T) {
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

func TestPrintBaselineStatus_NoPreviousBaseline(t *testing.T) {
	var buf bytes.Buffer
	baselines := []judgeworkspace.PreparedBaseline{{Project: "core", HasPrevious: false}}

	err := printBaselineStatus(&buf, baselines)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core")
	assert.Contains(t, buf.String(), "no previous baseline")
}

func TestPrintBaselineStatus_EmptyBaselines(t *testing.T) {
	var buf bytes.Buffer

	err := printBaselineStatus(&buf, nil)

	require.NoError(t, err)
	assert.Empty(t, buf.String())
}

type failWriter struct{}

func (f failWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestPrintBaselineStatus_WriteErrorWithPrevious(t *testing.T) {
	baselines := []judgeworkspace.PreparedBaseline{
		{Project: "core", HasPrevious: true, Source: "local", Fingerprints: 5, ArchViolations: 2},
	}

	err := printBaselineStatus(failWriter{}, baselines)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestPrintBaselineStatus_WriteErrorNoPrevious(t *testing.T) {
	baselines := []judgeworkspace.PreparedBaseline{{Project: "core", HasPrevious: false}}

	err := printBaselineStatus(failWriter{}, baselines)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func preparedWithOneBaseline() []judgeworkspace.PreparedBaseline {
	return []judgeworkspace.PreparedBaseline{{Project: "core", HasPrevious: true, Source: "local"}}
}

type failingSource struct {
	commitErr error
	branchErr error
}

func (f *failingSource) CommitSHA(_ context.Context, _ string) (string, error) {
	return "", f.commitErr
}

func (f *failingSource) Branch(_ context.Context, _ string) (string, error) {
	return "", f.branchErr
}

type issueVerifier struct {
	issues []string
	err    error
}

func (v *issueVerifier) VerifyStructure(_ string) ([]string, error) {
	return v.issues, v.err
}

func (v *issueVerifier) VerifyTooling(string, map[string][]string) ([]string, error) { return nil, nil }

func TestTerminal_AStructureIssueIsWrittenAsAListItem(t *testing.T) {
	var out bytes.Buffer

	err := terminal{writer: &out}.StructureIssue("missing .bazelrc")

	require.NoError(t, err)
	assert.Contains(t, out.String(), "missing .bazelrc")
}

func TestTerminal_AStructureIssueOfAJSONRunGoesToStderrAndStdoutStaysClean(t *testing.T) {
	var out, stderr bytes.Buffer

	err := terminal{writer: &out, stderr: &stderr, opts: Options{JSONOutput: true}}.StructureIssue("missing .bazelrc")

	require.NoError(t, err)
	assert.Empty(t, out.String())
	assert.Contains(t, stderr.String(), "missing .bazelrc")
}

func TestTerminal_AStructureIssueOfAJSONRunThatCannotBeWrittenFailsTheRun(t *testing.T) {
	err := terminal{writer: io.Discard, stderr: failWriter{}, opts: Options{JSONOutput: true}}.StructureIssue("missing file")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestTerminal_AStructureIssueThatCannotBeWrittenFailsTheRun(t *testing.T) {
	err := terminal{writer: failWriter{}}.StructureIssue("missing file")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestTerminal_AProjectStartedThatCannotBeWrittenFailsTheRun(t *testing.T) {
	err := terminal{writer: failWriter{}}.ProjectStarted("core", 1, 1)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestTerminal_JSONOutputWritesNothingAboutTheProgress(t *testing.T) {
	var out bytes.Buffer
	progress := terminal{writer: &out, opts: Options{JSONOutput: true}}

	require.NoError(t, progress.Started())
	require.NoError(t, progress.ProjectStarted("core", 1, 2))

	assert.Empty(t, out.String())
}

func TestTerminal_TheBaselineStatusIsNotWrittenForAnAbsoluteRun(t *testing.T) {
	var out bytes.Buffer

	err := terminal{writer: &out, opts: Options{Absolute: true}}.BaselinesPrepared(preparedWithOneBaseline())

	require.NoError(t, err)
	assert.Empty(t, out.String())
}

func TestTerminal_ACheckoutWithoutABranchIsWarnedOnStderrWithWhatToDo(t *testing.T) {
	var stderr bytes.Buffer

	err := terminal{writer: io.Discard, stderr: &stderr}.CheckoutWithoutBranch(true)

	require.NoError(t, err)
	assert.Equal(t, "warning: the checkout has no branch, so the run counts for the pull request but not for the state nor the baseline of a branch; pass --branch\n", stderr.String())
}

func TestTerminal_ACheckoutWithoutABranchSaysNothingOfAPullRequestThatIsNotFiled(t *testing.T) {
	var stderr bytes.Buffer

	err := terminal{writer: io.Discard, stderr: &stderr}.CheckoutWithoutBranch(false)

	require.NoError(t, err)
	assert.Equal(t, "warning: the checkout has no branch, so the run counts for neither the state nor the baseline of a branch; pass --branch\n", stderr.String())
	assert.NotContains(t, stderr.String(), "pull request")
}

func TestTerminal_TheNoticesAreLoggedAsWarningsWithTheirAttributes(t *testing.T) {
	var logs bytes.Buffer
	progress := terminal{log: slog.New(slog.NewTextHandler(&logs, nil))}

	progress.DefaultBranchDiffers(context.Background(), "backend", judgeworkspace.DefaultBranchDifference{ProjectKey: "my-service", Server: "master", Declared: "main"})

	assert.Contains(t, logs.String(), `project=backend server=master gavel.yaml=main "change it with"="PUT /api/v1/projects/my-service/default-branch"`)
}

func TestExplained_TheAdviceOfTheCommandIsAddedAtTheEnd(t *testing.T) {
	cause := errors.New("status 503")
	notKnown := fmt.Errorf("fetch baseline: status 401: no token was given: give one with GAVEL_TOKEN or --token: %w", sendtoserver.ErrNotAuthenticated)
	cases := map[string]struct {
		err  error
		want string
	}{
		"structure": {err: judgeworkspace.ErrStructureInvalid, want: "gavel structure invalid — run `gavel validate` to see what is missing and the command that repairs it"},
		"baseline": {err: judgeworkspace.BaselineOnServerUnreadableError{Server: "https://gavel.example.com", Cause: cause},
			want: "the baseline on the server https://gavel.example.com could not be read: status 503; without a server (--server, GAVEL_SERVER_URL or server.url in gavel.yaml) this run compares against .gavel/baseline"},
		"gate": {err: judgeworkspace.GateOnServerUnreadableError{Cause: cause},
			want: "the quality gate on the server could not be read: status 503; without a server (--server, GAVEL_SERVER_URL or server.url in gavel.yaml) this run uses the gate of gavel.yaml"},
		"anything else": {err: cause, want: "status 503"},
		"baseline of a server that does not know who asks": {err: judgeworkspace.BaselineOnServerUnreadableError{Server: "https://gavel.example.com", Cause: notKnown},
			want: "the baseline on the server https://gavel.example.com could not be read: " + notKnown.Error()},
		"gate of a server that does not know who asks": {err: judgeworkspace.GateOnServerUnreadableError{Cause: notKnown},
			want: "the quality gate on the server could not be read: " + notKnown.Error()},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			got := explained(each.err)

			assert.EqualError(t, got, each.want)
		})
	}
}

func TestExplained_KeepsTheCauseToBeFound(t *testing.T) {
	cause := errors.New("status 503")

	got := explained(judgeworkspace.BaselineOnServerUnreadableError{Server: "s", Cause: cause})

	assert.ErrorIs(t, got, cause)
}

func TestTerminal_AWarningThatCannotBeWrittenSaysSo(t *testing.T) {
	err := terminal{stderr: failWriter{}}.CheckoutWithoutBranch(true)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write warning: ")
}

func TestTerminal_WorkingWithoutATerminalIsSilent(t *testing.T) {
	var out bytes.Buffer

	finished := terminal{writer: &out}.Working(judgeworkspace.StepCollectingEvidence)
	finished()

	assert.Empty(t, out.String())
}

func TestTerminal_WorkingOnATerminalStopsWhenFinished(t *testing.T) {
	finished := terminal{writer: io.Discard, interactive: true}.Working(judgeworkspace.StepEvaluatingGate)

	assert.NotPanics(t, finished)
}

func TestWhyNotCompared_OnlyAnIncompleteAnalysisIsNotCompared(t *testing.T) {
	complete := judgeworkspace.ProjectResult{Name: "core"}
	incomplete := judgeworkspace.ProjectResult{Name: "core", ToolFailures: []evidencedto.ToolFailure{{Tool: "revive", Reason: "boom"}}}

	assert.Empty(t, whyNotCompared(complete))
	assert.Equal(t, "the analysis is incomplete", whyNotCompared(incomplete))
}
