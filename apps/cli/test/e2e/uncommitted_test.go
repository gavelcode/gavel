//go:build e2e

package e2e_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	uncommittedSecond = "second/second.go"
	uncommittedThird  = "third/third.go"
)

func uncommittedSource(pkg string) string {
	return fmt.Sprintf("// Package %s has nothing to report.\npackage %s\n\n// One returns one.\nfunc One() int { return 1 }\n", pkg, pkg)
}

type uncommittedScene struct {
	workspace string
	config    string
	fake      *recordingGitHub
}

func (scene *uncommittedScene) git(t *testing.T, args ...string) string {
	t.Helper()
	return judgeGit(t, scene.workspace, args...)
}

func (scene *uncommittedScene) head(t *testing.T) string {
	t.Helper()
	return strings.TrimSpace(scene.git(t, "rev-parse", "HEAD"))
}

func (scene *uncommittedScene) commitEverything(t *testing.T) string {
	t.Helper()
	scene.git(t, "add", "-A")
	scene.git(t, "commit", "-q", "--allow-empty", "-m", "work")
	return scene.head(t)
}

func (scene *uncommittedScene) judge(t *testing.T, args ...string) gavelResult {
	t.Helper()
	command := []string{"judge"}
	if scene.config != "" {
		command = append(command, "--config="+scene.config)
	}
	return runGavelInDir(t, scene.workspace, append(command, args...)...)
}

func (scene *uncommittedScene) report(t *testing.T, args ...string) gavelResult {
	t.Helper()
	environment := []string{"GITHUB_API_URL=" + scene.fake.url(), "GITHUB_TOKEN=" + acceptedGitHubToken, "GITHUB_REPOSITORY=" + reportedRepository}
	return runGavelWithEnvironment(t, scene.workspace, environment, append([]string{"report"}, args...)...)
}

func (scene *uncommittedScene) forgetWhatGithubSaw() {
	scene.fake.mutex.Lock()
	defer scene.fake.mutex.Unlock()
	scene.fake.requests = nil
	scene.fake.checks = nil
	scene.fake.comments = map[string][]*githubComment{}
}

func uncommittedProjects() string {
	return declaration(
		gatedProject("alpha", "//second/...", goTools, openFindingsGate),
		gatedProject("beta", "//third/...", goTools, openFindingsGate),
	)
}

func uncommittedPackages(t *testing.T, workspace string) {
	t.Helper()
	for _, pkg := range []string{"second", "third"} {
		createdFile(t, workspace, pkg+"/"+pkg+".go", uncommittedSource(pkg))
		createdFile(t, workspace, pkg+"/BUILD.bazel", goLibraryBuild(pkg, "github.com/example/go-repo/"+pkg))
	}
}

func newUncommittedScene(t *testing.T) *uncommittedScene {
	t.Helper()
	workspace := usableWorkspace(t)
	uncommittedPackages(t, workspace)
	scene := &uncommittedScene{workspace: workspace, config: declared(t, "uncommitted", uncommittedProjects()), fake: startRecordingGitHub(t)}
	changedFile(t, workspace, ".gitignore", "bazel-*\n.gavel-e2e-configs/\n")
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(filepath.Join(workspace, ".git"))) })
	scene.git(t, "init", "-q", "-b", "main")
	scene.commitEverything(t)
	return scene
}

func (scene *uncommittedScene) nothingPublished(t *testing.T, result gavelResult, project string, files ...string) {
	t.Helper()
	assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	assert.Empty(t, scene.fake.received(), "nothing is sent to GitHub")
	assert.Contains(t, result.Stderr, project)
	assert.Contains(t, result.Stderr, "commit")
	assert.Contains(t, result.Stderr, "gavel judge")
	for _, file := range files {
		assert.Contains(t, result.Stderr, file)
	}
}

func (scene *uncommittedScene) publishedOn(t *testing.T, result gavelResult, commit string) {
	t.Helper()
	require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	check := scene.fake.onlyCheck(t)
	assert.Equal(t, commit, check.text("head_sha"))
}

func requireJudged(t *testing.T, result gavelResult) {
	t.Helper()
	require.Contains(t, []int{0, 1}, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	require.Empty(t, strings.TrimSpace(result.Stderr), "stderr: %s", result.Stderr)
}

func TestUncommitted_AChangeInATrackedFileIsNotPublishedAndTheSameTreeCommittedIs(t *testing.T) {
	scene := newUncommittedScene(t)
	changedFile(t, scene.workspace, uncommittedSecond, uncommittedSource("second")+"\n// Two returns two.\nfunc Two() int { return 2 }\n")

	judged := scene.judge(t, "--json", "--project=alpha")
	requireJudged(t, judged)
	alpha := judgedProjects(t, judged)["alpha"]
	assert.Contains(t, alpha.noteCodes(), "uncommitted_changes")
	for _, note := range alpha.Notes {
		if note.Code == "uncommitted_changes" {
			assert.Contains(t, note.Text, uncommittedSecond)
		}
	}
	scene.nothingPublished(t, scene.report(t), "alpha", uncommittedSecond)

	commit := scene.commitEverything(t)
	again := scene.judge(t, "--json", "--project=alpha")
	requireJudged(t, again)
	assert.NotContains(t, judgedProjects(t, again)["alpha"].noteCodes(), "uncommitted_changes", "the control: the same tree, committed")
	scene.publishedOn(t, scene.report(t), commit)
}

func TestUncommitted_AChangeThatIsOnlyStagedIsNotPublished(t *testing.T) {
	scene := newUncommittedScene(t)
	changedFile(t, scene.workspace, uncommittedSecond, uncommittedSource("second")+"\n// Two returns two.\nfunc Two() int { return 2 }\n")
	scene.git(t, "add", uncommittedSecond)
	require.Equal(t, "M  "+uncommittedSecond, strings.TrimSpace(scene.git(t, "status", "--short", "--", uncommittedSecond)))

	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))

	scene.nothingPublished(t, scene.report(t), "alpha", uncommittedSecond)
}

func TestUncommitted_ADeletedFileIsNotPublished(t *testing.T) {
	scene := newUncommittedScene(t)
	createdFile(t, scene.workspace, "second/gone.go", "package second\n\n// Gone returns zero.\nfunc Gone() int { return 0 }\n")
	scene.commitEverything(t)
	require.NoError(t, os.Remove(filepath.Join(scene.workspace, "second", "gone.go")))

	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))

	scene.nothingPublished(t, scene.report(t), "alpha", "second/gone.go")
}

func TestUncommitted_ANewSourceFileThatAGlobTargetReadsIsNotPublished(t *testing.T) {
	scene := newUncommittedScene(t)
	createdFile(t, scene.workspace, "second/extra.go", "package second\n\n// Extra returns three.\nfunc Extra() int { return 3 }\n")

	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))

	scene.nothingPublished(t, scene.report(t), "alpha", "second/extra.go")
}

func TestUncommitted_ANewSourceFileWithItsBuildChangedIsNotPublished(t *testing.T) {
	scene := newUncommittedScene(t)
	createdFile(t, scene.workspace, "second/listed.go", "package second\n\n// Listed returns four.\nfunc Listed() int { return 4 }\n")
	changedFile(t, scene.workspace, "second/BUILD.bazel", strings.Replace(goLibraryBuild("second", "github.com/example/go-repo/second"), `glob(["*.go"])`, `["second.go", "listed.go"]`, 1))

	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))

	scene.nothingPublished(t, scene.report(t), "alpha", "second/BUILD.bazel", "second/listed.go")
}

func TestUncommitted_ANewBuildFileThatIsNotTrackedIsNotPublished(t *testing.T) {
	scene := newUncommittedScene(t)
	createdFile(t, scene.workspace, "other/BUILD.bazel", "# a package that nobody reads\n")

	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))

	scene.nothingPublished(t, scene.report(t), "alpha", "other/BUILD.bazel")
}

func TestUncommitted_AFileThatIsNotTrackedAndNobodyReadsIsPublished(t *testing.T) {
	scene := newUncommittedScene(t)
	createdFile(t, scene.workspace, "out.sarif", "{}\n")
	createdFile(t, scene.workspace, "second/notes.txt", "a target does not list this\n")
	createdFile(t, scene.workspace, "credentials.json", "{}\n")

	judged := scene.judge(t, "--json", "--project=alpha")
	requireJudged(t, judged)
	assert.NotContains(t, judgedProjects(t, judged)["alpha"].noteCodes(), "uncommitted_changes")

	scene.publishedOn(t, scene.report(t), scene.head(t))
}

func TestUncommitted_WhatGavelWritesItselfDoesNotCountAndTwoJudgesInARowBothPublish(t *testing.T) {
	scene := newUncommittedScene(t)
	head := scene.head(t)

	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))
	require.DirExists(t, filepath.Join(scene.workspace, ".gavel", "baseline", "alpha"))
	require.FileExists(t, filepath.Join(scene.workspace, ".gavel", "results", "alpha", "verdict.json"))
	judgedBeta := scene.judge(t, "--json", "--project=beta")
	requireJudged(t, judgedBeta)
	assert.NotContains(t, judgedProjects(t, judgedBeta)["beta"].noteCodes(), "uncommitted_changes", "the baseline and the results that the first judge wrote are not changes")

	scene.publishedOn(t, scene.report(t), head)
}

func TestUncommitted_AChangedBaselineFileDoesNotCount(t *testing.T) {
	scene := newUncommittedScene(t)
	baseline := filepath.Join(scene.workspace, ".gavel", "baseline", "alpha", "note.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(baseline), 0o755))
	require.NoError(t, os.WriteFile(baseline, []byte("{}\n"), 0o644))
	scene.commitEverything(t)
	require.NoError(t, os.WriteFile(baseline, []byte("{\"changed\":true}\n"), 0o644))
	require.Contains(t, scene.git(t, "status", "--short"), ".gavel/baseline/alpha/note.json")

	requireJudged(t, scene.judge(t, "--json", "--project=alpha", "--no-baseline-update"))

	scene.publishedOn(t, scene.report(t), scene.head(t))
}

func TestUncommitted_AChangeInTheDeclarationOfGavelIsNotPublished(t *testing.T) {
	scene := newUncommittedScene(t)
	createdFile(t, scene.workspace, ".gavel/extra.yaml", "a: b\n")

	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))

	scene.nothingPublished(t, scene.report(t), "alpha", ".gavel/extra.yaml")
}

func TestUncommitted_TheCheckAndTheCommentOfAPullRequestAreNotPublishedEither(t *testing.T) {
	scene := newUncommittedScene(t)
	changedFile(t, scene.workspace, uncommittedSecond, uncommittedSource("second")+"\n// Two returns two.\nfunc Two() int { return 2 }\n")
	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))

	scene.nothingPublished(t, scene.report(t, "--pr=7"), "alpha", uncommittedSecond)

	commit := scene.commitEverything(t)
	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))
	scene.publishedOn(t, scene.report(t, "--pr=7"), commit)
	assert.Len(t, scene.fake.commentsOn("/repos/"+reportedRepository+"/issues/7/comments"), 1, "the control: the comment goes with the check")
}

func TestUncommitted_ACommitGivenToReportDoesNotSwitchTheRuleOff(t *testing.T) {
	scene := newUncommittedScene(t)
	changedFile(t, scene.workspace, uncommittedSecond, uncommittedSource("second")+"\n// Two returns two.\nfunc Two() int { return 2 }\n")
	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))

	scene.nothingPublished(t, scene.report(t, "--commit="+scene.head(t)), "alpha", uncommittedSecond)

	commit := scene.commitEverything(t)
	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))
	scene.publishedOn(t, scene.report(t, "--commit="+commit), commit)
}

func TestUncommitted_ACommitGivenToJudgeDoesNotSwitchTheRuleOff(t *testing.T) {
	scene := newUncommittedScene(t)
	changedFile(t, scene.workspace, uncommittedSecond, uncommittedSource("second")+"\n// Two returns two.\nfunc Two() int { return 2 }\n")

	judged := scene.judge(t, "--json", "--project=alpha", "--commit=abc123", "--branch=main")
	requireJudged(t, judged)
	assert.Contains(t, judgedProjects(t, judged)["alpha"].noteCodes(), "uncommitted_changes")

	scene.nothingPublished(t, scene.report(t), "alpha", uncommittedSecond)
}

func TestUncommitted_TheReportOfAProjectThatWasJudgedCleanGoesWhileAnotherIsNotPublished(t *testing.T) {
	scene := newUncommittedScene(t)
	changedFile(t, scene.workspace, uncommittedSecond, uncommittedSource("second")+"\n// Two returns two.\nfunc Two() int { return 2 }\n")
	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))
	require.NoError(t, os.WriteFile(filepath.Join(scene.workspace, uncommittedSecond), []byte(uncommittedSource("second")), 0o644))
	require.Empty(t, strings.TrimSpace(scene.git(t, "diff", "--stat")))
	requireJudged(t, scene.judge(t, "--json", "--project=beta"))

	scene.nothingPublished(t, scene.report(t, "--project=alpha"), "alpha", uncommittedSecond)
	scene.publishedOn(t, scene.report(t, "--project=beta"), scene.head(t))
}

func TestUncommitted_AWorkspaceInASubdirectoryLooksOnlyAtItsOwnFiles(t *testing.T) {
	outside := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(outside, "work"), 0o755))
	workspace := copiedWorkspaceAt(t, filepath.Join(outside, "work"))
	require.NoError(t, os.RemoveAll(filepath.Join(workspace, ".gavel", "results")))
	uncommittedPackages(t, workspace)
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "gavel.yaml"), []byte(uncommittedProjects()), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "README.md"), []byte("outside\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(outside, ".gitignore"), []byte("bazel-*\n"), 0o644))
	scene := &uncommittedScene{workspace: workspace, fake: startRecordingGitHub(t)}
	judgeGit(t, outside, "init", "-q", "-b", "main")
	judgeGit(t, outside, "add", "-A")
	judgeGit(t, outside, "commit", "-q", "-m", "base")

	require.NoError(t, os.WriteFile(filepath.Join(outside, "README.md"), []byte("outside, changed\n"), 0o644))
	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))
	head := strings.TrimSpace(judgeGit(t, outside, "rev-parse", "HEAD"))
	scene.publishedOn(t, scene.report(t), head)
	scene.forgetWhatGithubSaw()

	require.NoError(t, os.WriteFile(filepath.Join(workspace, uncommittedSecond), []byte(uncommittedSource("second")+"\n// Two returns two.\nfunc Two() int { return 2 }\n"), 0o644))
	requireJudged(t, scene.judge(t, "--json", "--project=alpha"))
	refused := scene.report(t)
	scene.nothingPublished(t, refused, "alpha", uncommittedSecond)
	assert.NotContains(t, refused.Stderr, "work/"+uncommittedSecond, "the paths are told from the workspace")
}

func TestUncommitted_ARunWithoutAServerSaysItInTheNoteAndTheSummaryButADryRunATargetFileAndALintSayNothing(t *testing.T) {
	scene := newUncommittedScene(t)
	changedFile(t, scene.workspace, uncommittedSecond, uncommittedSource("second")+"\n// Two returns two.\nfunc Two() int { return 2 }\n")

	summary := scene.judge(t, "--summary", "--project=alpha")
	assert.Contains(t, summary.Stdout, uncommittedSecond)
	text := scene.judge(t, "--project=alpha")
	assert.Contains(t, text.Stdout, uncommittedSecond)

	dry := scene.judge(t, "--json", "--project=alpha", "--dry-run")
	assert.NotContains(t, dry.Stdout, "uncommitted_changes")
	targeted := scene.judge(t, "--json", "--target-file="+uncommittedSecond)
	assert.NotContains(t, targeted.Stdout, "uncommitted_changes")
	linted := runGavelInDir(t, scene.workspace, "lint", "--config="+scene.config, "--json", "--project=alpha")
	assert.NotContains(t, linted.Stdout, "uncommitted_changes")
}

func TestUncommitted_FilesInTheNoteAreAtMostFiveAndSayHowManyMore(t *testing.T) {
	scene := newUncommittedScene(t)
	for position := 0; position < 8; position++ {
		createdFile(t, scene.workspace, fmt.Sprintf("second/f%d.go", position), fmt.Sprintf("package second\n\n// F%d returns one.\nfunc F%d() int { return 1 }\n", position, position))
	}

	judged := scene.judge(t, "--json", "--project=alpha")
	requireJudged(t, judged)
	var text string
	for _, note := range judgedProjects(t, judged)["alpha"].Notes {
		if note.Code == "uncommitted_changes" {
			text = note.Text
		}
	}
	require.NotEmpty(t, text)
	assert.Equal(t, 5, strings.Count(text, "second/f"), text)
	assert.Contains(t, text, "and 3 more")
	assert.Contains(t, scene.report(t).Stderr, "and 3 more")
}
