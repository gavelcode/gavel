package judgeworkspace_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

var errBoom = errors.New("boom")

type fakeSource struct {
	commit, branch       string
	commitErr, branchErr error
	asked                []string
	workspaces           []string
	tracked, untracked   []string
	changesErr           error
	changesAsked         int
	changesWorkspace     string
}

func (f *fakeSource) Changes(_ context.Context, workspace string) ([]string, []string, error) {
	f.changesAsked++
	f.changesWorkspace = workspace
	return f.tracked, f.untracked, f.changesErr
}

func (f *fakeSource) CommitSHA(_ context.Context, workspace string) (string, error) {
	f.asked = append(f.asked, "commit")
	f.workspaces = append(f.workspaces, workspace)
	return f.commit, f.commitErr
}

func (f *fakeSource) Branch(_ context.Context, workspace string) (string, error) {
	f.asked = append(f.asked, "branch")
	f.workspaces = append(f.workspaces, workspace)
	return f.branch, f.branchErr
}

type fakeVerifier struct {
	issues  []string
	err     error
	tooling []string
	asked   *map[string][]string
}

func (f fakeVerifier) VerifyStructure(string) ([]string, error) { return f.issues, f.err }

func (f fakeVerifier) VerifyTooling(_ string, selection map[string][]string) ([]string, error) {
	if f.asked != nil {
		*f.asked = selection
	}
	return f.tooling, f.err
}

type fakeRegistrar struct {
	view          declaredworkspace.Workspace
	err           error
	got           declaredworkspace.Request
	declared      []string
	declaredErr   error
	declaredAsked []declaredworkspace.Request
}

func (f *fakeRegistrar) Declared(_ context.Context, request declaredworkspace.Request) ([]string, error) {
	f.declaredAsked = append(f.declaredAsked, request)
	return f.declared, f.declaredErr
}

func (f *fakeRegistrar) Register(_ context.Context, request declaredworkspace.Request) (declaredworkspace.Workspace, error) {
	f.got = request
	return f.view, f.err
}

type fakeVerdicts struct {
	saved     [][]storedverdicts.Verdict
	forgotten [][]string
	events    []string
	left      [][]storedverdicts.Unfinished
	finished  [][]storedverdicts.Unfinished
	leaveErr  error
	marked    []storedverdicts.Unfinished
	err       error
}

func (f *fakeVerdicts) Leave(_ context.Context, _ string, runs []storedverdicts.Unfinished) error {
	f.events = append(f.events, "leave")
	f.left = append(f.left, runs)
	return f.leaveErr
}

func (f *fakeVerdicts) Finish(_ context.Context, _ string, runs []storedverdicts.Unfinished) error {
	f.events = append(f.events, "finish")
	f.finished = append(f.finished, runs)
	return nil
}

func (f *fakeVerdicts) Unfinished(context.Context, string) ([]storedverdicts.Unfinished, error) {
	return f.marked, nil
}

func (f *fakeVerdicts) Forget(_ context.Context, _ string, projects []string) error {
	f.events = append(f.events, "forget")
	f.forgotten = append(f.forgotten, projects)
	return nil
}

func (f *fakeVerdicts) Save(_ context.Context, _ string, verdicts []storedverdicts.Verdict) error {
	f.saved = append(f.saved, verdicts)
	return f.err
}

func (f *fakeVerdicts) Load(context.Context, string) (storedverdicts.Loaded, error) {
	return storedverdicts.Loaded{}, nil
}

type nobodyGates struct{}

func (nobodyGates) Enforce(context.Context, tenant.TenantID, projectvo.ProjectID, sendtoserver.Gate) error {
	return nil
}

type nobodyOwns struct{}

func (nobodyOwns) FindOwnerTarget(context.Context, string, string) (string, error) {
	return "//core:core", nil
}

func (nobodyOwns) ReadsFile(context.Context, string, string, string, map[string][]string, bool) (bool, error) {
	return true, nil
}

func (nobodyOwns) FilesListedBy(context.Context, string, []string, []string) (map[string]bool, error) {
	return nil, nil
}

type nobodySources struct{}

func (nobodySources) ReadSource(string, string) ([]byte, error) { return nil, nil }

type recordingProgress struct {
	calls     []string
	issues    []string
	failAt    string
	judgedFor []string
	skipped   []string
}

func (r *recordingProgress) ProjectSkipped(name, reason string) error {
	r.skipped = append(r.skipped, name+": "+reason)
	return nil
}

func (r *recordingProgress) record(call string) error {
	r.calls = append(r.calls, call)
	if r.failAt == call {
		return errBoom
	}
	return nil
}

func (r *recordingProgress) StructureIssue(issue string) error {
	r.issues = append(r.issues, issue)
	return r.record("structure issue")
}

func (r *recordingProgress) BaselinesPrepared([]judgeworkspace.PreparedBaseline) error {
	return r.record("baselines prepared")
}

func (r *recordingProgress) Started() error { return r.record("started") }

func (r *recordingProgress) ProjectStarted(string, int, int) error {
	return r.record("project started")
}

func (r *recordingProgress) Working(judgeworkspace.Step) func() {
	r.calls = append(r.calls, "working")
	return func() {}
}

func (r *recordingProgress) CheckoutWithoutBranch(missing judgeworkspace.MissingBranch) error {
	return r.record(fmt.Sprintf("checkout without branch, pull request filed: %t", missing == judgeworkspace.BranchMissingSentWithPullRequest))
}

func (r *recordingProgress) DefaultBranchDiffers(context.Context, string, judgeworkspace.DefaultBranchDifference) {
}

func (r *recordingProgress) Judged(result judgeworkspace.Result) error {
	for _, project := range result.Projects {
		r.judgedFor = append(r.judgedFor, project.Name)
	}
	return r.record("judged")
}

type fixture struct {
	deps      judgeworkspace.Dependencies
	source    *fakeSource
	registrar *fakeRegistrar
	verdicts  *fakeVerdicts
	progress  *recordingProgress
	projects  *projectmemory.ProjectRepository
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	projects := projectmemory.NewProjectRepository()
	caseFiles := casefilememory.NewCaseFileRepository()
	baselines := casefiletest.NewBaselines()
	policies := projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
	submitHandler := submit.NewHandler(
		createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{}),
		ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{}),
		finalize.NewHandler(caseFiles, policies, baselines, recordbaseline.NewHandler(caseFiles, policies, baselines)),
	)
	source := &fakeSource{commit: "abc123", branch: "main"}
	registrar := &fakeRegistrar{view: declaredworkspace.Workspace{TenantID: localTenantID}}
	verdicts := &fakeVerdicts{}
	return &fixture{
		deps: judgeworkspace.Dependencies{
			Submit:         submitHandler,
			Collect:        collectevidence.NewHandler(nil, nil, nil, nil, nil, nil),
			Registrar:      registrar,
			Baselines:      baselines,
			SourceContext:  source,
			Verifier:       fakeVerifier{},
			Files:          osFiles{},
			TargetResolver: nobodyOwns{},
			Connector:      func(string, string, string) (judgeworkspace.RemoteServer, error) { return nil, errors.New("no server") },
			Sources:        nobodySources{},
			ProjectGates:   nobodyGates{},
			Verdicts:       verdicts,
			Log:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		},
		source:    source,
		registrar: registrar,
		verdicts:  verdicts,
		progress:  &recordingProgress{},
		projects:  projects,
	}
}

func (setup *fixture) execute(t *testing.T, workspace string, opts ...judgeworkspace.CommandOption) (judgeworkspace.Result, error) {
	t.Helper()
	command, err := judgeworkspace.NewCommand(workspace, opts...)
	require.NoError(t, err)
	result, err := judgeworkspace.NewHandler(setup.deps).Execute(context.Background(), command, setup.progress)
	if err != nil {
		return result, fmt.Errorf("execute: %w", err)
	}
	return result, nil
}

func TestNewHandler_PanicsWithoutWhatItNeeds(t *testing.T) {
	without := map[string]func(*judgeworkspace.Dependencies){
		"Submit":         func(d *judgeworkspace.Dependencies) { d.Submit = nil },
		"Collect":        func(d *judgeworkspace.Dependencies) { d.Collect = nil },
		"Registrar":      func(d *judgeworkspace.Dependencies) { d.Registrar = nil },
		"Baselines":      func(d *judgeworkspace.Dependencies) { d.Baselines = nil },
		"SourceContext":  func(d *judgeworkspace.Dependencies) { d.SourceContext = nil },
		"Verifier":       func(d *judgeworkspace.Dependencies) { d.Verifier = nil },
		"Files":          func(d *judgeworkspace.Dependencies) { d.Files = nil },
		"TargetResolver": func(d *judgeworkspace.Dependencies) { d.TargetResolver = nil },
		"Connector":      func(d *judgeworkspace.Dependencies) { d.Connector = nil },
		"Sources":        func(d *judgeworkspace.Dependencies) { d.Sources = nil },
		"ProjectGates":   func(d *judgeworkspace.Dependencies) { d.ProjectGates = nil },
		"Verdicts":       func(d *judgeworkspace.Dependencies) { d.Verdicts = nil },
	}
	for name, remove := range without {
		t.Run(name, func(t *testing.T) {
			deps := newFixture(t).deps
			remove(&deps)

			assert.PanicsWithValue(t, "judgeworkspace: "+name+" must not be nil", func() {
				judgeworkspace.NewHandler(deps)
			})
		})
	}
}

func TestNewHandler_TheLoggerIsOptional(t *testing.T) {
	deps := newFixture(t).deps
	deps.Log = nil

	assert.NotPanics(t, func() { judgeworkspace.NewHandler(deps) })
}

func TestExecute_AWorkspaceWithStructureIssuesTellsEachOneAndStops(t *testing.T) {
	setup := newFixture(t)
	setup.deps.Verifier = fakeVerifier{issues: []string{"missing .bazelrc", "bad MODULE.bazel"}}

	_, err := setup.execute(t, "/ws")

	require.ErrorIs(t, err, judgeworkspace.ErrStructureInvalid)
	assert.Equal(t, []string{"missing .bazelrc", "bad MODULE.bazel"}, setup.progress.issues)
	assert.Empty(t, setup.registrar.got.Workspace, "the config is not read when the structure is invalid")
}

func TestExecute_AToolWhoseModuleIsMissingStopsTheRunBeforeBazelSeesIt(t *testing.T) {
	setup := newFixture(t)
	var asked map[string][]string
	setup.deps.Verifier = fakeVerifier{tooling: []string{"bazel_dep(name = \"gavel_tools_java\") is declared neither in MODULE.bazel nor in .gavel/gavel.MODULE.bazel, and the tooling needs it"}, asked: &asked}
	setup.registrar.view = declaredworkspace.Workspace{TenantID: localTenantID, Projects: []declaredworkspace.Project{
		{Name: "a", ToolSelection: map[string][]string{"go": {"golangci-lint"}}},
		{Name: "b", ToolSelection: map[string][]string{"java": {"pmd"}, "go": {"archtest"}}},
	}}

	_, err := setup.execute(t, "/ws")

	require.ErrorIs(t, err, judgeworkspace.ErrStructureInvalid)
	assert.Contains(t, setup.progress.issues[0], "gavel_tools_java")
	assert.Equal(t, map[string][]string{"go": {"golangci-lint", "archtest"}, "java": {"pmd"}}, asked)
}

func TestExecute_AVerifierThatFailsStopsTheRun(t *testing.T) {
	setup := newFixture(t)
	setup.deps.Verifier = fakeVerifier{err: errBoom}

	_, err := setup.execute(t, "/ws")

	require.ErrorIs(t, err, errBoom)
}

func TestExecute_TheConfigIsReadWithWhatWasGivenByHand(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.execute(t, "/ws",
		judgeworkspace.WithConfig("my.yaml"), judgeworkspace.WithProject("core"),
		judgeworkspace.WithServer("https://gavel.example.com", "tok"))

	require.NoError(t, err)
	assert.Equal(t, declaredworkspace.Request{Workspace: "/ws", ConfigPath: "my.yaml", Project: "core", ServerAddress: "https://gavel.example.com", ServerToken: "tok"}, setup.registrar.got)
}

func TestExecute_ABrokenConfigIsReportedAfterLoadConfig(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.err = errors.New("parse gavel config: invalid")

	_, err := setup.execute(t, "/ws")

	require.EqualError(t, err, "execute: load config: parse gavel config: invalid")
}

func TestExecute_ASourceThatCannotSayTheCommitOrTheBranchStopsTheRun(t *testing.T) {
	cases := map[string]struct {
		source *fakeSource
		opts   []judgeworkspace.CommandOption
	}{
		"commit": {source: &fakeSource{commitErr: errBoom}},
		"branch": {source: &fakeSource{branchErr: errBoom}, opts: []judgeworkspace.CommandOption{judgeworkspace.WithCommit("sha")}},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			setup.deps.SourceContext = each.source

			_, err := setup.execute(t, "/ws", each.opts...)

			require.ErrorIs(t, err, errBoom)
		})
	}
}

func TestExecute_TheCommitAndTheBranchAreThoseOfTheWorkspaceThatIsJudged(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	assert.Equal(t, []string{"/ws", "/ws"}, setup.source.workspaces)
}

func TestExecute_WhatWasGivenByHandIsNotAskedOfTheSource(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.execute(t, "/ws", judgeworkspace.WithCommit("sha"), judgeworkspace.WithBranch("feature"))

	require.NoError(t, err)
	assert.Empty(t, setup.source.asked)
}

func TestExecute_AServerThatCannotBeReachedStopsTheRunWithItsOwnError(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.view.ServerURL = "https://gavel.example.com"
	setup.deps.Connector = func(string, string, string) (judgeworkspace.RemoteServer, error) { return nil, errBoom }

	_, err := setup.execute(t, "/ws")

	require.ErrorIs(t, err, errBoom)
}

func TestExecute_ATargetFileOutsideTheWorkspaceStopsTheRunBeforeAnyProject(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.view.Projects = []declaredworkspace.Project{{Name: "core", Key: "core", ID: coreProjectID, TargetPattern: "//core/...", DefaultBranch: "main"}}

	_, err := setup.execute(t, t.TempDir(), judgeworkspace.WithTargetFile("../elsewhere.go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "outside the workspace")
	assert.NotContains(t, setup.progress.calls, "project started")
}

func TestExecute_TheProgressIsToldInOrderAndTheVerdictIsStored(t *testing.T) {
	setup := newFixture(t)

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	assert.Equal(t, []string{"baselines prepared", "started", "judged"}, setup.progress.calls)
	assert.Empty(t, result.Projects)
	assert.False(t, result.StartedAt.IsZero())
	assert.Len(t, setup.verdicts.saved, 1)
}

func TestExecute_AFindingsOnlyRunStoresNoVerdict(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.execute(t, "/ws", judgeworkspace.FindingsOnly())

	require.NoError(t, err)
	assert.Empty(t, setup.verdicts.saved)
}

func TestExecute_ADryRunStoresNoVerdict(t *testing.T) {
	setup := newFixture(t)

	_, err := setup.execute(t, "/ws", judgeworkspace.DryRun())

	require.NoError(t, err)
	assert.Empty(t, setup.verdicts.saved)
}

func TestExecute_AVerdictThatCannotBeStoredIsReportedAsTheResultsCache(t *testing.T) {
	setup := newFixture(t)
	setup.verdicts.err = errBoom

	_, err := setup.execute(t, "/ws")

	require.ErrorIs(t, err, errBoom)
	assert.Contains(t, err.Error(), "execute: write results cache: ")
}

func TestExecute_ProgressThatFailsStopsTheRunWhereItFails(t *testing.T) {
	for _, step := range []string{"baselines prepared", "started", "judged"} {
		t.Run(step, func(t *testing.T) {
			setup := newFixture(t)
			setup.progress.failAt = step

			_, err := setup.execute(t, "/ws")

			require.ErrorIs(t, err, errBoom)
			assert.Equal(t, step, setup.progress.calls[len(setup.progress.calls)-1])
			assert.Empty(t, setup.verdicts.saved, "a verdict that could not be shown is not stored")
		})
	}
}
