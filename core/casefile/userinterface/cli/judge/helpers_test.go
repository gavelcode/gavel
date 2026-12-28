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

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	localTenantID = "11111111-1111-1111-1111-111111111111"
	coreProjectID = "33333333-3333-3333-3333-333333333333"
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

func helperDeps() deps {
	return deps{
		baselines: casefiletest.NewBaselines(),
		log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func TestPrepareBaselines_EmptyProjectsReturnsEmpty(t *testing.T) {
	dependencies := helperDeps()

	result, err := prepareBaselines(context.Background(), dependencies, localTenantID, nil, "")
	require.NoError(t, err)

	assert.Empty(t, result.Baselines)
}

func TestPrepareBaselines_ReturnsBaselines(t *testing.T) {
	dependencies := helperDeps()
	projects := []declaredworkspace.Project{
		{ID: "33333333-3333-3333-3333-333333333333", Key: "core", Name: "core", DefaultBranch: "main"},
	}

	result, err := prepareBaselines(context.Background(), dependencies, localTenantID, projects, "")
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "core", result.Baselines[0].ProjectName)
	assert.False(t, result.Baselines[0].HasPrevious)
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

func TestPrepareBaselines_AsksTheServerForTheKeyOfTheProject(t *testing.T) {
	server := &fakeRemoteServer{}
	dependencies := helperDeps()
	dependencies.server = server
	projects := []declaredworkspace.Project{
		{ID: "33333333-3333-3333-3333-333333333333", Key: "my-service", Name: "My Service", DefaultBranch: "main"},
	}

	result, err := prepareBaselines(context.Background(), dependencies, localTenantID, projects, "")
	require.NoError(t, err)

	assert.Equal(t, []string{"my-service"}, server.fetched)
	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "My Service", result.Baselines[0].ProjectName)
}

func TestPrepareBaselines_WithServer(t *testing.T) {
	server := &fakeRemoteServer{}
	dependencies := helperDeps()
	dependencies.server = server
	projects := []declaredworkspace.Project{
		{ID: "33333333-3333-3333-3333-333333333333", Key: "core", Name: "core", DefaultBranch: "main"},
	}

	result, err := prepareBaselines(context.Background(), dependencies, localTenantID, projects, "")
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, []string{"core"}, server.fetched)
	assert.True(t, result.Baselines[0].HasPrevious)
	assert.Equal(t, "server", result.Baselines[0].Source)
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

type scriptedServer struct {
	sendtoserver.Server
	remote *preparebaseline.RemoteBaseline
	err    error
}

func (s *scriptedServer) PublishedGate(context.Context, string) (sendtoserver.Gate, error) {
	return sendtoserver.Gate{}, nil
}

func (s *scriptedServer) DeclareGavelspace(context.Context, string, []string) error { return nil }

func (s *scriptedServer) DefaultBranch(context.Context, string) (string, error) {
	return "", preparebaseline.ErrRemoteProjectNotFound
}

func (s *scriptedServer) FetchBaseline(context.Context, string) (*preparebaseline.RemoteBaseline, error) {
	return s.remote, s.err
}

func seededLocalBaseline(t *testing.T) deps {
	t.Helper()
	dependencies := helperDeps()
	tenantID, err := tenant.ParseTenantID(localTenantID)
	require.NoError(t, err)
	projectID, err := projectvo.ParseProjectID(coreProjectID)
	require.NoError(t, err)
	casefiletest.SeedBaseline(t, dependencies.baselines, tenantID, projectID, "main", casefiletest.Standing([]string{"fp-local"}, nil))
	return dependencies
}

func coreProjects() []declaredworkspace.Project {
	return []declaredworkspace.Project{{ID: coreProjectID, Key: "core", Name: "core", DefaultBranch: "main"}}
}

func TestPrepareBaselines_ALocalRunWithAServerNeverComparesAgainstTheLocalBaselineWhenTheServerHasNone(t *testing.T) {
	dependencies := seededLocalBaseline(t)
	dependencies.server = &scriptedServer{err: fmt.Errorf("status 404: %w", preparebaseline.ErrRemoteBaselineNotFound)}

	result, err := prepareBaselines(context.Background(), dependencies, localTenantID, coreProjects(), "https://gavel.example.com")

	require.NoError(t, err)
	require.Len(t, result.Baselines, 1)
	assert.False(t, result.Baselines[0].HasPrevious)
	assert.Empty(t, result.Baselines[0].Source)
}

func TestPrepareBaselines_ALocalRunWithAServerFailsNamingServerAndProjectWhenTheBaselineCannotBeRead(t *testing.T) {
	dependencies := seededLocalBaseline(t)
	cause := errors.New("status 503")
	dependencies.server = &scriptedServer{err: cause}

	_, err := prepareBaselines(context.Background(), dependencies, localTenantID, coreProjects(), "https://gavel.example.com")

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "https://gavel.example.com")
	assert.Contains(t, err.Error(), "core")
	assert.Contains(t, err.Error(), ".gavel/baseline")
	assert.Contains(t, err.Error(), "GAVEL_SERVER_URL")
}

func TestPrepareBaselines_ARunThatWillBeSentFailsWhenTheBaselineOfTheServerCannotBeRead(t *testing.T) {
	dependencies := seededLocalBaseline(t)
	cause := errors.New("status 503")
	dependencies.server = &scriptedServer{err: cause}

	_, err := prepareBaselines(context.Background(), dependencies, localTenantID, coreProjects(), "https://gavel.example.com")

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "https://gavel.example.com")
}

func TestPrepareBaselines_WithoutAServerAnUnreadableLocalBaselineStopsTheRun(t *testing.T) {
	dependencies := helperDeps()
	dependencies.baselines.(*casefiletest.Baselines).FindErr = fmt.Errorf(".gavel/baseline/core/findings: %w", baseline.ErrBaselineUnreadable)

	_, err := prepareBaselines(context.Background(), dependencies, localTenantID, coreProjects(), "")

	require.ErrorIs(t, err, baseline.ErrBaselineUnreadable)
	assert.Contains(t, err.Error(), "core")
}

func TestPrepareBaselines_WithoutAServerTheLocalBaselineStillCounts(t *testing.T) {
	dependencies := seededLocalBaseline(t)

	result, err := prepareBaselines(context.Background(), dependencies, localTenantID, coreProjects(), "")

	require.NoError(t, err)
	assert.True(t, result.Baselines[0].HasPrevious)
	assert.Equal(t, "local", result.Baselines[0].Source)
}
