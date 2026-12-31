package judgeworkspace_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

type listedByTargets struct {
	nobodyOwns
	listed map[string]bool
	err    error
	asked  int
	labels []string
	files  []string
}

func (r *listedByTargets) FilesListedBy(_ context.Context, _ string, labels, files []string) (map[string]bool, error) {
	r.asked++
	r.labels = labels
	r.files = files
	if r.err != nil {
		return nil, r.err
	}
	read := map[string]bool{}
	for _, file := range files {
		read[file] = r.listed[file]
	}
	return read, nil
}

type withoutRepositoryError struct{}

func (withoutRepositoryError) WithoutGit() bool { return true }

func (withoutRepositoryError) Error() string { return "not a git repository" }

func aJudgedProject(t *testing.T, setup *fixture) {
	t.Helper()
	setup.deps.Collect = collectevidence.NewHandler(looksOnlyWhenToldTools{}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	project := theProject("core")
	project.TargetPattern = "//core/..."
	project.ToolSelection = map[string][]string{"go": {"golangci-lint"}}
	setup.declare(t, project)
}

func uncommittedNote(result judgeworkspace.ProjectResult) (judgeworkspace.Note, bool) {
	for _, note := range result.Notes() {
		if note.Code() == judgeworkspace.NoteUncommittedChanges {
			return note, true
		}
	}
	return judgeworkspace.Note{}, false
}

func TestExecute_AWorkspaceWithAChangedTrackedFileSaysItAndStoresIt(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	setup.source.tracked = []string{"core/b.go", "core/a.go"}

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.Equal(t, []string{"core/a.go", "core/b.go"}, result.Projects[0].UncommittedChanges)
	note, found := uncommittedNote(result.Projects[0])
	require.True(t, found)
	assert.Contains(t, note.Text(), "core/a.go, core/b.go")
	assert.Equal(t, "/ws", setup.source.changesWorkspace)
	require.Len(t, setup.verdicts.saved, 1)
	assert.Equal(t, []string{"core/a.go", "core/b.go"}, setup.verdicts.saved[0][0].UncommittedChanges)
}

func TestExecute_AWorkspaceThatIsTheSameAsTheCommitSaysNothing(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.Empty(t, result.Projects[0].UncommittedChanges)
	_, found := uncommittedNote(result.Projects[0])
	assert.False(t, found)
	assert.Empty(t, setup.verdicts.saved[0][0].UncommittedChanges)
}

func TestExecute_TheNoteNamesAtMostFiveFilesAndHowManyMore(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	setup.source.tracked = []string{"a", "b", "c", "d", "e", "f", "g", "h"}

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	note, found := uncommittedNote(result.Projects[0])
	require.True(t, found)
	assert.Contains(t, note.Text(), "a, b, c, d, e and 3 more")
	assert.Equal(t, 8, len(result.Projects[0].UncommittedChanges), "the stored list is whole")
}

func TestExecute_WhatGavelWritesItselfIsNeverAChange(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	setup.source.tracked = []string{".gavel/baseline/core/findings.json", ".gavel/results/core/verdict.json", "MODULE.bazel.lock"}
	setup.source.untracked = []string{".gavel/baseline/core/new.json", ".gavel/results/core/unfinished"}

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	assert.Empty(t, result.Projects[0].UncommittedChanges)
}

func TestExecute_AFileThatIsNotTrackedCountsWhenATargetOfTheProjectReadsIt(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	resolver := &listedByTargets{listed: map[string]bool{"core/new.go": true}}
	setup.deps.TargetResolver = resolver
	setup.source.untracked = []string{"core/new.go", "out.sarif", "credentials.json"}

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	assert.Equal(t, []string{"core/new.go"}, result.Projects[0].UncommittedChanges)
	assert.Equal(t, 1, resolver.asked)
	assert.Equal(t, []string{"//core/..."}, resolver.labels)
	assert.ElementsMatch(t, []string{"core/new.go", "out.sarif", "credentials.json"}, resolver.files)
}

func TestExecute_AFileThatIsNotTrackedAndNobodyReadsIsNotAChange(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	setup.deps.TargetResolver = &listedByTargets{}
	setup.source.untracked = []string{"out.sarif", "credentials.json"}

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	assert.Empty(t, result.Projects[0].UncommittedChanges)
}

func TestExecute_AFileThatSaysHowToBuildOrJudgeCountsWithoutAskingBazel(t *testing.T) {
	names := []string{"BUILD", "BUILD.bazel", "pkg/BUILD.bazel", "rules.bzl", "tools/lint/mark.bzl", "MODULE.bazel", "WORKSPACE", "WORKSPACE.bazel", ".bazelrc", ".bazelversion", ".bazelignore", ".gavel/gavel.yaml", ".gavel/extra/other.yml"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			aJudgedProject(t, setup)
			resolver := &listedByTargets{}
			setup.deps.TargetResolver = resolver
			setup.source.untracked = []string{name}

			result, err := setup.execute(t, "/ws")

			require.NoError(t, err)
			assert.Equal(t, []string{name}, result.Projects[0].UncommittedChanges)
			assert.Zero(t, resolver.asked, "there is no file left to ask about")
		})
	}
}

func TestExecute_BazelIsAskedOnlyAboutTheFilesThatNothingElseDecided(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	resolver := &listedByTargets{}
	setup.deps.TargetResolver = resolver
	setup.source.untracked = []string{"BUILD.bazel", ".gavel/baseline/core/x.json", "out.sarif"}

	_, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	assert.Equal(t, []string{"out.sarif"}, resolver.files)
}

func TestExecute_WhenBazelCannotSayWhatAFileThatIsNotTrackedChangesItCounts(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	setup.deps.TargetResolver = &listedByTargets{err: errBoom}
	setup.source.untracked = []string{"core/new.go"}

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	assert.Equal(t, []string{"core/new.go"}, result.Projects[0].UncommittedChanges, "never clean by default")
}

func TestExecute_AWorkspaceThatIsNotARepositoryIsJudgedWhenTheCommitAndTheBranchAreGiven(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	setup.source.changesErr = withoutRepositoryError{}

	result, err := setup.execute(t, "/ws", judgeworkspace.WithCommit("sha"), judgeworkspace.WithBranch("main"))

	require.NoError(t, err)
	assert.Empty(t, result.Projects[0].UncommittedChanges)
}

func TestExecute_AnyOtherFailureOfGitStopsTheRun(t *testing.T) {
	cases := map[string]error{"other": errBoom, "not a repository without both flags": withoutRepositoryError{}}
	for name, failure := range cases {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			aJudgedProject(t, setup)
			setup.source.changesErr = failure
			var opts []judgeworkspace.CommandOption
			if name == "other" {
				opts = []judgeworkspace.CommandOption{judgeworkspace.WithCommit("sha"), judgeworkspace.WithBranch("main")}
			}

			_, err := setup.execute(t, "/ws", opts...)

			require.Error(t, err)
			assert.Empty(t, setup.verdicts.saved)
		})
	}
}

func TestExecute_ARunThatStoresNothingNorSendsAnythingDoesNotAskGitNorBazel(t *testing.T) {
	cases := map[string][]judgeworkspace.CommandOption{
		"dry run":     {judgeworkspace.DryRun()},
		"quick":       {judgeworkspace.FindingsOnly()},
		"target file": {judgeworkspace.WithTargetFile("core/a.go")},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			aJudgedProject(t, setup)
			resolver := &listedByTargets{}
			setup.deps.TargetResolver = resolver
			setup.source.tracked = []string{"core/a.go"}
			setup.source.untracked = []string{"core/new.go"}

			result, err := setup.execute(t, t.TempDir(), opts...)

			if err == nil {
				for _, project := range result.Projects {
					assert.Empty(t, project.UncommittedChanges)
				}
			}
			assert.Zero(t, setup.source.changesAsked)
			assert.Zero(t, resolver.asked)
		})
	}
}

func TestExecute_ACommitGivenByHandDoesNotSwitchTheRuleOff(t *testing.T) {
	setup := newFixture(t)
	aJudgedProject(t, setup)
	setup.source.tracked = []string{"core/a.go"}

	result, err := setup.execute(t, "/ws", judgeworkspace.WithCommit("sha"), judgeworkspace.WithBranch("main"))

	require.NoError(t, err)
	assert.Equal(t, []string{"core/a.go"}, result.Projects[0].UncommittedChanges)
}

type judgingServer struct {
	*recordingServer
	*scriptedServer
	declared int
	gates    int
}

func (s *judgingServer) PublishedGate(ctx context.Context, key string) (sendtoserver.Gate, error) {
	s.gates++
	return s.scriptedServer.PublishedGate(ctx, key)
}

func (s *judgingServer) DeclareGavelspace(context.Context, string, []string) error {
	s.declared++
	return nil
}

func serverSetup(t *testing.T) (*fixture, *judgingServer) {
	t.Helper()
	setup := newFixture(t)
	aJudgedProject(t, setup)
	setup.registrar.view.ServerURL = sendingServer
	remote := &judgingServer{recordingServer: newRecordingServer(), scriptedServer: &scriptedServer{}}
	setup.deps.Connector = func(string, string, string) (judgeworkspace.RemoteServer, error) { return remote, nil }
	return setup, remote
}

func TestExecute_AgainstAServerAWorkspaceWithChangesIsJudgedHereAndNothingIsSent(t *testing.T) {
	setup, remote := serverSetup(t)
	setup.source.tracked = []string{"core/a.go"}

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.Equal(t, judgeworkspace.JudgedByLocal, result.Projects[0].JudgedBy)
	assert.Empty(t, remote.calls, "no run, no evidence, no pull request, no gate adopted on the server")
	assert.Zero(t, remote.declared, "the gavelspace is not declared by a run that was not sent")
	assert.Equal(t, 1, remote.gates, "the gate is the one of the server, read as for any run that the server does not judge")
	_, found := uncommittedNote(result.Projects[0])
	assert.True(t, found)
}

func TestExecute_AgainstAServerTheSameWorkspaceWithoutChangesIsSent(t *testing.T) {
	setup, remote := serverSetup(t)

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	assert.Equal(t, judgeworkspace.JudgedByServer, result.Projects[0].JudgedBy)
	assert.NotEmpty(t, remote.calls)
	assert.Equal(t, 1, remote.declared)
	_, found := uncommittedNote(result.Projects[0])
	assert.False(t, found)
}

func TestExecute_AgainstAServerAPullRequestOfAWorkspaceWithChangesIsNotFiledAndTheNoteSaysWhy(t *testing.T) {
	setup, remote := serverSetup(t)
	setup.source.tracked = []string{"core/a.go"}

	result, err := setup.execute(t, t.TempDir(), judgeworkspace.WithPullRequest(judgeworkspace.PullRequest{Number: 7, Title: "fix"}))

	require.NoError(t, err)
	assert.Empty(t, remote.filings)
	assert.Contains(t, result.Projects[0].PullRequestNotFiled, "not committed")
	assert.NotContains(t, result.Projects[0].PullRequestNotFiled, "does not update the baseline")
}

func TestExecute_AProjectThatCouldNotBeJudgedCarriesTheChangesToo(t *testing.T) {
	setup := newFixture(t)
	setup.declare(t, theProject("ghost"))
	setup.source.tracked = []string{"core/a.go"}

	result, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.NotEmpty(t, result.Projects[0].NotJudged)
	assert.Equal(t, []string{"core/a.go"}, result.Projects[0].UncommittedChanges)
}

func TestExecute_TheNoteSaysWhatIsNotDoneWithTheRun(t *testing.T) {
	alone := newFixture(t)
	aJudgedProject(t, alone)
	alone.source.tracked = []string{"core/a.go"}
	connected, _ := serverSetup(t)
	connected.source.tracked = []string{"core/a.go"}

	here, err := alone.execute(t, "/ws")
	require.NoError(t, err)
	against, err := connected.execute(t, t.TempDir())
	require.NoError(t, err)

	withoutServer, _ := uncommittedNote(here.Projects[0])
	assert.Equal(t, "`gavel report` will not publish this run, because it judged changes that are not committed (core/a.go): commit them and judge again to publish it.", withoutServer.Text())
	withServer, _ := uncommittedNote(against.Projects[0])
	assert.Equal(t, "This run was not sent to the server, because it judged changes that are not committed (core/a.go): commit them and judge again to publish it.", withServer.Text())
}

func TestPullRequestNotFiled_NamesTheChangesWhenTheyAreWhatKeptTheRunHere(t *testing.T) {
	opts := judgeworkspace.Options{PRNumber: 3, UncommittedChanges: []string{"a.go", "b.go"}}

	assert.Contains(t, judgeworkspace.PullRequestNotFiled(opts, true, "main"), "not committed")
	assert.Contains(t, judgeworkspace.PullRequestNotFiled(opts, true, "main"), "a.go, b.go")
	opts.NoBaselineUpdate = true
	assert.Contains(t, judgeworkspace.PullRequestNotFiled(opts, true, "main"), "the run was not sent to the server")
	assert.Equal(t, "there is no server to file it on", judgeworkspace.PullRequestNotFiled(judgeworkspace.Options{PRNumber: 3, UncommittedChanges: []string{"a.go"}}, false, "main"))
}

func TestServerJudges_NotARunWithChangesThatAreNotCommitted(t *testing.T) {
	assert.True(t, judgeworkspace.Options{}.ServerJudges(true))
	assert.False(t, judgeworkspace.Options{UncommittedChanges: []string{"a.go"}}.ServerJudges(true))
}
