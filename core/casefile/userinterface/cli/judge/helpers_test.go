package judge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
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

func (f *failingSource) CommitSHA(_ context.Context) (string, error) {
	return "", f.commitErr
}

func (f *failingSource) Branch(_ context.Context) (string, error) {
	return "", f.branchErr
}

type issueVerifier struct {
	issues []string
	err    error
}

func (v *issueVerifier) VerifyStructure(_ string) ([]string, error) {
	return v.issues, v.err
}

func TestTerminal_AStructureIssueIsWrittenAsAListItem(t *testing.T) {
	var out bytes.Buffer

	err := terminal{writer: &out}.StructureIssue("missing .bazelrc")

	require.NoError(t, err)
	assert.Contains(t, out.String(), "missing .bazelrc")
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

func TestTerminal_AWarningGoesToStderrWithItsPrefix(t *testing.T) {
	var stderr bytes.Buffer

	err := terminal{writer: io.Discard, stderr: &stderr}.Warn("the checkout has no branch")

	require.NoError(t, err)
	assert.Equal(t, "warning: the checkout has no branch\n", stderr.String())
}

func TestTerminal_AWarningThatCannotBeWrittenSaysSo(t *testing.T) {
	err := terminal{stderr: failWriter{}}.Warn("x")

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
