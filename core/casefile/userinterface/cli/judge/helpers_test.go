package judge

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

const (
	localTenantID = "11111111-1111-1111-1111-111111111111"
)

var errHelper = errors.New("helper error")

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

func TestResolveGitInfo_CommitSHAError(t *testing.T) {
	src := &failingSource{commitErr: errHelper}

	_, _, err := resolveGitInfo(context.Background(), src, "", "")

	assert.ErrorIs(t, err, errHelper)
}

func TestResolveGitInfo_BranchError(t *testing.T) {
	src := &failingSource{branchErr: errHelper}

	_, _, err := resolveGitInfo(context.Background(), src, "sha", "")

	assert.ErrorIs(t, err, errHelper)
}

func TestValidateStructure_NoIssues(t *testing.T) {
	var buf bytes.Buffer
	verifier := &issueVerifier{issues: nil}

	err := validateStructure(&buf, verifier, "/workspace")

	require.NoError(t, err)
	assert.Empty(t, buf.String())
}

func TestValidateStructure_WithIssues(t *testing.T) {
	var buf bytes.Buffer
	verifier := &issueVerifier{issues: []string{"missing .bazelrc", "bad MODULE.bazel"}}

	err := validateStructure(&buf, verifier, "/workspace")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "gavel structure invalid")
	assert.Contains(t, buf.String(), "missing .bazelrc")
	assert.Contains(t, buf.String(), "bad MODULE.bazel")
}

func TestValidateStructure_VerifierError(t *testing.T) {
	var buf bytes.Buffer
	verifier := &issueVerifier{err: errHelper}

	err := validateStructure(&buf, verifier, "/workspace")

	assert.ErrorIs(t, err, errHelper)
}

func TestHasFailedVerdict_NoResults(t *testing.T) {
	assert.False(t, hasUnapprovedVerdict(nil))
}

func TestHasFailedVerdict_AllPass(t *testing.T) {
	results := []judgeworkspace.Result{
		{Verdict: "pass"},
		{Verdict: "pass"},
	}
	assert.False(t, hasUnapprovedVerdict(results))
}

func TestHasFailedVerdict_AnOutcomeThatIsNotPassDoesNotApprove(t *testing.T) {
	for _, outcome := range []string{"warning", "", "unknown"} {
		assert.True(t, hasUnapprovedVerdict([]judgeworkspace.Result{{Verdict: "pass"}, {Verdict: outcome}}), outcome)
	}
}

func TestHasFailedVerdict_OneFails(t *testing.T) {
	results := []judgeworkspace.Result{
		{Verdict: "pass"},
		{Verdict: "fail"},
	}
	assert.True(t, hasUnapprovedVerdict(results))
}

func TestPrintBaselineStatus_WithPreviousBaseline(t *testing.T) {
	var buf bytes.Buffer
	result := preparebaseline.Result{
		Baselines: []preparebaseline.ProjectBaseline{
			{ProjectName: "core", FingerprintCount: 42, ArchIDs: []string{"a", "b", "c"}, HasPrevious: true, Source: "local"},
		},
	}

	err := printBaselineStatus(&buf, result)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core")
	assert.Contains(t, buf.String(), "baseline")
}

func TestPrintBaselineStatus_NoPreviousBaseline(t *testing.T) {
	var buf bytes.Buffer
	result := preparebaseline.Result{
		Baselines: []preparebaseline.ProjectBaseline{
			{ProjectName: "core", HasPrevious: false},
		},
	}

	err := printBaselineStatus(&buf, result)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core")
	assert.Contains(t, buf.String(), "no previous baseline")
}

func TestPrintBaselineStatus_EmptyBaselines(t *testing.T) {
	var buf bytes.Buffer
	result := preparebaseline.Result{Baselines: nil}

	err := printBaselineStatus(&buf, result)

	require.NoError(t, err)
	assert.Empty(t, buf.String())
}

type failWriter struct{}

func (f failWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestValidateStructure_WriteError(t *testing.T) {
	verifier := &issueVerifier{issues: []string{"missing file"}}

	err := validateStructure(failWriter{}, verifier, "/workspace")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestPrintBaselineStatus_WriteErrorWithPrevious(t *testing.T) {
	result := preparebaseline.Result{
		Baselines: []preparebaseline.ProjectBaseline{
			{ProjectName: "core", HasPrevious: true, Source: "local", FingerprintCount: 5, ArchIDs: []string{"a", "b"}},
		},
	}

	err := printBaselineStatus(failWriter{}, result)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestPrintBaselineStatus_WriteErrorNoPrevious(t *testing.T) {
	result := preparebaseline.Result{
		Baselines: []preparebaseline.ProjectBaseline{
			{ProjectName: "core", HasPrevious: false},
		},
	}

	err := printBaselineStatus(failWriter{}, result)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

type fakeRemoteServer struct {
	sendtoserver.Server
	fetched []string
}

func (f *fakeRemoteServer) PublishedGate(context.Context, string) (sendtoserver.Gate, error) {
	return sendtoserver.Gate{}, nil
}

func (f *fakeRemoteServer) DeclareGavelspace(context.Context, string, []string) error { return nil }

func (f *fakeRemoteServer) DefaultBranch(context.Context, string) (string, error) {
	return "", preparebaseline.ErrRemoteProjectNotFound
}

func (f *fakeRemoteServer) FetchBaseline(_ context.Context, projectKey string) (*preparebaseline.RemoteBaseline, error) {
	f.fetched = append(f.fetched, projectKey)
	return &preparebaseline.RemoteBaseline{HasPrevious: true, Fingerprints: map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"fp1", "fp2"}}}, nil
}

func TestBridgeSpecsMapsProjectBridgesToCollectSpecs(t *testing.T) {
	project := declaredworkspace.Project{Bridges: []declaredworkspace.Bridge{
		{Name: "shellcheck", Aspect: "//t:s.bzl%s", SARIFSuffix: ".shellcheck.sarif", BuildFlags: []string{"--f"}},
	}}

	specs := bridgeSpecs(project)

	require.Len(t, specs, 1)
	assert.Equal(t, "shellcheck", specs[0].Name)
	assert.Equal(t, "//t:s.bzl%s", specs[0].Aspect)
	assert.Equal(t, ".shellcheck.sarif", specs[0].SARIFSuffix)
	assert.Equal(t, []string{"--f"}, specs[0].BuildFlags)
}
