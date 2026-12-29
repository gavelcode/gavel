package git_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/git"
)

func isolatedGit(t *testing.T) {
	t.Helper()
	skipIfNoGit(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{
		"-c", "user.name=test",
		"-c", "user.email=test@test.com",
		"-c", "commit.gpgsign=false",
		"-c", "init.defaultBranch=main",
	}, args...)
	cmd := exec.CommandContext(t.Context(), "git", full...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return string(out)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func commitAll(t *testing.T, dir, msg string) {
	t.Helper()
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", msg)
}

func repoWithBase(t *testing.T, files map[string]string) string {
	t.Helper()
	isolatedGit(t)
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "checkout", "-b", "main")
	for name, content := range files {
		writeFile(t, dir, name, content)
	}
	commitAll(t, dir, "base")
	runGit(t, dir, "checkout", "-b", "feature")
	return dir
}

func changedLines(t *testing.T, workspace string) (map[string][]int, error) {
	t.Helper()
	got, err := git.NewSourceContext().ChangedLines(context.Background(), workspace, "main")
	if err != nil {
		return nil, fmt.Errorf("changed lines: %w", err)
	}
	return got, nil
}

func TestChangedLinesIgnoresNoPrefixConfig(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "config", "diff.noprefix", "true")
	writeFile(t, dir, "a.go", "one\ntwo\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"a.go": {2}}, got)
}

func TestChangedLinesIgnoresColorConfig(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "config", "color.ui", "always")
	runGit(t, dir, "config", "color.diff", "always")
	writeFile(t, dir, "a.go", "one\ntwo\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"a.go": {2}}, got)
}

func TestChangedLinesIgnoresExternalDiff(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	script := filepath.Join(t.TempDir(), "extdiff.sh")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\necho external diff output\n"), 0o755))
	runGit(t, dir, "config", "diff.external", script)
	writeFile(t, dir, "a.go", "one\ntwo\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"a.go": {2}}, got)
}

func TestChangedLinesAttributesAccentedFileNames(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"zeta.go": "one\n", "café.go": "one\n"})
	writeFile(t, dir, "café.go", "one\ntwo\n")
	writeFile(t, dir, "zeta.go", "one\ntwo\nthree\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"café.go": {2}, "zeta.go": {2, 3}}, got)
}

func TestChangedLinesHandlesFileNamesWithSpaces(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"my file.go": "one\n"})
	writeFile(t, dir, "my file.go", "one\ntwo\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"my file.go": {2}}, got)
}

func TestChangedLinesHandlesFileNamesWithQuotes(t *testing.T) {
	dir := repoWithBase(t, map[string]string{`we"ird.go`: "one\n"})
	writeFile(t, dir, `we"ird.go`, "one\ntwo\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{`we"ird.go`: {2}}, got)
}

func TestChangedLinesIsRelativeToWorkspaceSubfolder(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"sub/a.go": "one\n", "other/b.go": "one\n"})
	writeFile(t, dir, "sub/a.go", "one\ntwo\n")
	writeFile(t, dir, "other/b.go", "one\ntwo\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, filepath.Join(dir, "sub"))

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"a.go": {2}}, got)
}

func TestChangedLinesDropsDeletedFiles(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"gone.go": "one\n", "kept.go": "one\n"})
	require.NoError(t, os.Remove(filepath.Join(dir, "gone.go")))
	writeFile(t, dir, "kept.go", "one\ntwo\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"kept.go": {2}}, got)
}

func TestChangedLinesFallsBackToOriginBranch(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "update-ref", "refs/remotes/origin/main", "main")
	runGit(t, dir, "branch", "-D", "main")
	writeFile(t, dir, "a.go", "one\ntwo\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"a.go": {2}}, got)
}

func TestChangedLinesPrefersLocalBranchOverOrigin(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "update-ref", "refs/remotes/origin/main", "main")
	writeFile(t, dir, "a.go", "one\ntwo\n")
	commitAll(t, dir, "change")
	runGit(t, dir, "branch", "-f", "main", "feature")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestChangedLinesErrorNamesBothRefsWhenNoBaseExists(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "branch", "-D", "main")

	_, err := changedLines(t, dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "main")
	assert.Contains(t, err.Error(), "origin/main")
}

func TestChangedLinesErrorOnShallowCloneWithoutCommonHistory(t *testing.T) {
	origin := repoWithBase(t, map[string]string{"a.go": "one\n"})
	writeFile(t, origin, "a.go", "one\ntwo\n")
	commitAll(t, origin, "feature work")
	writeFile(t, origin, "a.go", "one\ntwo\nthree\n")
	commitAll(t, origin, "more feature work")
	runGit(t, origin, "checkout", "main")
	writeFile(t, origin, "m.go", "m\n")
	commitAll(t, origin, "main moves")
	runGit(t, origin, "checkout", "feature")

	clone := filepath.Join(t.TempDir(), "clone")
	runGit(t, origin, "clone", "--depth=1", "--no-single-branch", "file://"+origin, clone)
	runGit(t, clone, "checkout", "feature")

	_, err := changedLines(t, clone)

	require.Error(t, err)
}

func TestChangedLinesRejectsBaseRefsThatAreNotBranches(t *testing.T) {
	for _, base := range []string{"HEAD", "--octopus", "main~3", "main^", "feature", "@"} {
		t.Run(base, func(t *testing.T) {
			dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
			for _, line := range []string{"two", "three", "four", "five"} {
				writeFile(t, dir, "a.go", line+"\n")
				commitAll(t, dir, line)
			}
			runGit(t, dir, "update-ref", "refs/remotes/origin/main", "main")

			got, err := git.NewSourceContext().ChangedLines(context.Background(), dir, base)

			if base == "feature" {
				require.NoError(t, err, "a real local branch is accepted")
				return
			}
			require.Error(t, err)
			assert.Nil(t, got)
		})
	}
}

func TestChangedLinesCountsWhatIsNotCommittedYet(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"not staged": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, dir, "a.go", "one\ntwo\n")
		},
		"staged": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, dir, "a.go", "one\ntwo\n")
			runGit(t, dir, "add", "a.go")
		},
		"staged and edited again": func(t *testing.T, dir string) {
			t.Helper()
			writeFile(t, dir, "a.go", "one\ntwo\n")
			runGit(t, dir, "add", "a.go")
			writeFile(t, dir, "a.go", "one\ntwo\nthree\n")
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
			change(t, dir)

			got, err := changedLines(t, dir)

			require.NoError(t, err)
			if name == "staged and edited again" {
				assert.Equal(t, map[string][]int{"a.go": {2, 3}}, got)
				return
			}
			assert.Equal(t, map[string][]int{"a.go": {2}}, got)
		})
	}
}

func TestChangedLinesAddsCommittedAndUncommittedChanges(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n", "b.go": "one\n"})
	writeFile(t, dir, "a.go", "one\ntwo\n")
	commitAll(t, dir, "committed")
	writeFile(t, dir, "b.go", "one\ntwo\n")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"a.go": {2}, "b.go": {2}}, got)
}

func TestChangedLinesCountsEveryLineOfAnUntrackedFile(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	writeFile(t, dir, "new.go", "one\ntwo\nthree\n")
	writeFile(t, dir, "sub/deep/also.go", "one\ntwo")
	writeFile(t, dir, "empty.go", "")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"new.go": {1, 2, 3}, "sub/deep/also.go": {1, 2}}, got)
}

func TestChangedLinesIgnoresUntrackedFilesThatGitIgnores(t *testing.T) {
	dir := repoWithBase(t, map[string]string{".gitignore": "ignored.go\nbuild/\n", "a.go": "one\n"})
	writeFile(t, dir, "ignored.go", "one\ntwo\n")
	writeFile(t, dir, "build/out.go", "one\n")
	writeFile(t, dir, "kept.go", "one\n")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"kept.go": {1}}, got)
}

func TestChangedLinesSkipsABinaryUntrackedFile(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "image.png"), []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\nmore\nlines\n"), 0o644))
	writeFile(t, dir, "text.go", "one\n")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"text.go": {1}}, got)
}

func TestChangedLinesNamesUntrackedFilesWithSpacesAndAccents(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	writeFile(t, dir, "my file.go", "one\ntwo\n")
	writeFile(t, dir, "café/niño.go", "one\n")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"my file.go": {1, 2}, "café/niño.go": {1}}, got)
}

func TestChangedLinesDropsAFileDeletedFromTheWorkingTree(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"gone.go": "one\n", "kept.go": "one\n"})
	require.NoError(t, os.Remove(filepath.Join(dir, "gone.go")))
	writeFile(t, dir, "kept.go", "one\ntwo\n")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"kept.go": {2}}, got)
}

func TestChangedLinesOfAnUntrackedFileAreRelativeToTheWorkspaceSubfolder(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"sub/a.go": "one\n", "other/b.go": "one\n"})
	writeFile(t, dir, "sub/new.go", "one\ntwo\n")
	writeFile(t, dir, "other/new.go", "one\n")

	got, err := changedLines(t, filepath.Join(dir, "sub"))

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"new.go": {1, 2}}, got)
}

func TestChangedLinesOfACleanCheckoutAreThoseOfTheCommits(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	writeFile(t, dir, "a.go", "one\ntwo\n")
	writeFile(t, dir, "new.go", "one\n")
	commitAll(t, dir, "change")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"a.go": {2}, "new.go": {1}}, got)
}

func TestChangedLinesIgnoresTheInterHunkContextOfTheConfig(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "1\n2\n3\n4\n5\n6\n7\n"})
	runGit(t, dir, "config", "diff.interHunkContext", "10")
	writeFile(t, dir, "a.go", "1\nX\n3\n4\n5\nY\n7\n")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"a.go": {2, 6}}, got)
}

func TestChangedLinesIgnoresTheRenameSettingOfTheConfig(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"old.go": "1\n2\n3\n4\n5\n6\n7\n8\n"})
	runGit(t, dir, "config", "diff.renames", "false")
	runGit(t, dir, "mv", "old.go", "new.go")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestChangedLinesDoNotCountWhatTheRemoteBranchBroughtWhenTheLocalOneIsBehind(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "checkout", "main")
	runGit(t, dir, "checkout", "-b", "ahead")
	writeFile(t, dir, "others.go", "theirs\n")
	commitAll(t, dir, "the work of others")
	runGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	runGit(t, dir, "checkout", "-b", "mine")
	writeFile(t, dir, "mine.go", "mine\n")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"mine.go": {1}}, got)
}

func TestChangedLinesAreTakenFromTheLocalBranchWhenItIsTheNearer(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	runGit(t, dir, "checkout", "main")
	writeFile(t, dir, "local.go", "local\n")
	commitAll(t, dir, "local main moved on")
	runGit(t, dir, "checkout", "-b", "mine")
	writeFile(t, dir, "mine.go", "mine\n")

	got, err := changedLines(t, dir)

	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"mine.go": {1}}, got)
}

func TestBranchIsCalledByItsNameWhenATagHasTheSameOne(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "tag", "v1.2")
	runGit(t, dir, "checkout", "-b", "v1.2")

	branch, err := git.NewSourceContext().Branch(context.Background(), dir)

	require.NoError(t, err)
	assert.Equal(t, "v1.2", branch)
}

func TestBranchOfADetachedHeadStaysAsItWas(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "checkout", "--detach")

	branch, err := git.NewSourceContext().Branch(context.Background(), dir)

	require.NoError(t, err)
	assert.Equal(t, "HEAD", branch)
}

func TestChangedLinesSaysTheBranchIsMissingWithAnErrorOfItsOwn(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	runGit(t, dir, "branch", "-D", "main")

	_, err := changedLines(t, dir)

	var missing git.BranchNotFoundError
	require.ErrorAs(t, err, &missing)
	assert.True(t, missing.BranchNotFound())
}

func TestChangedLinesKeepsTheReasonGitGivesForARepositoryItRefuses(t *testing.T) {
	isolatedGit(t)
	dir := t.TempDir()

	_, err := changedLines(t, dir)

	require.Error(t, err)
	var missing git.BranchNotFoundError
	assert.NotErrorAs(t, err, &missing, "a repository git refuses is not a missing branch")
	assert.Contains(t, err.Error(), "not a git repository")
}

func TestChangedLinesKeepsTheReasonOfAFileThatCannotBeRead(t *testing.T) {
	dir := repoWithBase(t, map[string]string{"a.go": "one\n"})
	writeFile(t, dir, "secret.go", "package secret\n")
	require.NoError(t, os.Chmod(filepath.Join(dir, "secret.go"), 0))

	_, err := changedLines(t, dir)

	require.Error(t, err)
	var missing git.BranchNotFoundError
	assert.NotErrorAs(t, err, &missing)
	assert.Contains(t, err.Error(), "permission denied")
	assert.Contains(t, err.Error(), "secret.go")
}
