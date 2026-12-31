package git_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/git"
)

func write(t *testing.T, dir, relative, content string) {
	t.Helper()
	path := filepath.Join(dir, relative)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func changes(t *testing.T, dir string) (tracked, untracked []string) {
	t.Helper()
	tracked, untracked, err := git.NewSourceContext().Changes(context.Background(), dir)
	require.NoError(t, err)
	return tracked, untracked
}

func TestACleanWorkspaceHasNoChanges(t *testing.T) {
	dir := initGitRepo(t)

	tracked, untracked := changes(t, dir)

	assert.Empty(t, tracked)
	assert.Empty(t, untracked)
}

func TestAModifiedFileAStagedFileAndADeletedFileAreTrackedChanges(t *testing.T) {
	dir := initGitRepo(t)
	write(t, dir, "staged.txt", "one\n")
	write(t, dir, "deleted.txt", "one\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "more")
	write(t, dir, "file.txt", "changed\n")
	write(t, dir, "staged.txt", "changed\n")
	gitRun(t, dir, "add", "staged.txt")
	require.NoError(t, os.Remove(filepath.Join(dir, "deleted.txt")))

	tracked, untracked := changes(t, dir)

	assert.ElementsMatch(t, []string{"file.txt", "staged.txt", "deleted.txt"}, tracked)
	assert.Empty(t, untracked)
}

func TestAFileThatIsNotTrackedIsToldApartAndAnIgnoredOneIsNotTold(t *testing.T) {
	dir := initGitRepo(t)
	write(t, dir, ".gitignore", "ignored.txt\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "ignore")
	write(t, dir, "ignored.txt", "x\n")
	write(t, dir, "new/deep/new.go", "package deep\n")

	tracked, untracked := changes(t, dir)

	assert.Empty(t, tracked)
	assert.Equal(t, []string{"new/deep/new.go"}, untracked)
}

func TestARenameTellsTheTwoPaths(t *testing.T) {
	dir := initGitRepo(t)
	gitRun(t, dir, "mv", "file.txt", "moved.txt")

	tracked, _ := changes(t, dir)

	assert.ElementsMatch(t, []string{"file.txt", "moved.txt"}, tracked)
}

func TestNamesWithSpacesNewlinesAndNonAsciiLettersAreToldAsTheyAre(t *testing.T) {
	dir := initGitRepo(t)
	names := []string{"with space.txt", "line\nbreak.txt", "ñandú ü.txt", "tab\there.txt", "\"quoted\".txt"}
	for _, name := range names {
		write(t, dir, name, "x\n")
	}

	_, untracked := changes(t, dir)

	assert.ElementsMatch(t, names, untracked)
}

func TestAWorkspaceInASubdirectoryTellsOnlyWhatIsUnderItRelativeToIt(t *testing.T) {
	dir := initGitRepo(t)
	write(t, dir, "work/inside.txt", "one\n")
	write(t, dir, "outside.txt", "one\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "work")
	write(t, dir, "work/inside.txt", "changed\n")
	write(t, dir, "outside.txt", "changed\n")
	write(t, dir, "work/sub/new.txt", "new\n")
	write(t, dir, "other/new.txt", "new\n")

	tracked, untracked := changes(t, filepath.Join(dir, "work"))

	assert.Equal(t, []string{"inside.txt"}, tracked)
	assert.Equal(t, []string{"sub/new.txt"}, untracked)
}

func TestAWorkspaceReachedThroughALinkIsTheSameWorkspace(t *testing.T) {
	dir := initGitRepo(t)
	write(t, dir, "work/inside.txt", "one\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "work")
	write(t, dir, "work/inside.txt", "changed\n")
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(filepath.Join(dir, "work"), link))

	tracked, _ := changes(t, link)

	assert.Equal(t, []string{"inside.txt"}, tracked)
}

func TestAChangeInsideASubmoduleIsATrackedChangeOfTheSubmodule(t *testing.T) {
	dir := initGitRepo(t)
	library := initGitRepo(t)
	gitRun(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", library, "lib")
	gitRun(t, dir, "commit", "-m", "submodule")
	tracked, untracked := changes(t, dir)
	require.Empty(t, tracked)
	require.Empty(t, untracked)
	write(t, dir, "lib/file.txt", "changed\n")

	tracked, _ = changes(t, dir)

	assert.Equal(t, []string{"lib"}, tracked)
}

type withoutGit interface{ WithoutGit() bool }

func requireWithoutGit(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var without withoutGit
	require.ErrorAs(t, err, &without)
	assert.True(t, without.WithoutGit())
	assert.NotContains(t, err.Error(), "exit status")
}

func TestWithoutARepositoryTheErrorSaysSoAndCanBeToldApart(t *testing.T) {
	skipIfNoGit(t)

	_, _, err := git.NewSourceContext().Changes(context.Background(), t.TempDir())

	requireWithoutGit(t, err)
	assert.Contains(t, err.Error(), "is not a git repository")
}

func TestWithoutGitInstalledTheErrorSaysSoAndCanBeToldApart(t *testing.T) {
	dir := initGitRepo(t)
	t.Setenv("PATH", t.TempDir())

	_, _, err := git.NewSourceContext().Changes(context.Background(), dir)

	requireWithoutGit(t, err)
	assert.Contains(t, err.Error(), "git was not found in the PATH")
}

func TestGitIsAskedInEnglishSoItsAnswerIsUnderstoodInAnyLanguage(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$LC_ALL\" = C ]; then echo 'fatal: not a git repository' >&2; else echo 'fatal: no es un repositorio git' >&2; fi\nexit 128\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LC_ALL", "es_ES.UTF-8")

	_, _, err := git.NewSourceContext().Changes(context.Background(), t.TempDir())

	requireWithoutGit(t, err)
}

func TestARepositoryThatGitRefusesToReadIsAnErrorThatCarriesWhatGitSaid(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\necho 'fatal: detected dubious ownership in repository' >&2\nexit 128\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	_, _, err := git.NewSourceContext().Changes(context.Background(), t.TempDir())

	require.ErrorContains(t, err, "dubious ownership")
	var without withoutGit
	assert.NotErrorAs(t, err, &without)
}

func TestWhenTheTimeRunsOutWhileGitIsAskedWhatChangedTheTimeIsBlamed(t *testing.T) {
	dir := initGitRepo(t)
	expired, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-expired.Done()

	_, _, err := git.NewSourceContext().Changes(expired, dir)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), "--timeout")
}

func TestAskingWhatChangedTakesNoLockOnTheRepository(t *testing.T) {
	dir := initGitRepo(t)
	write(t, dir, "file.txt", "changed\n")
	before, err := os.Stat(filepath.Join(dir, ".git", "index"))
	require.NoError(t, err)

	changes(t, dir)

	after, err := os.Stat(filepath.Join(dir, ".git", "index"))
	require.NoError(t, err)
	assert.Equal(t, before.ModTime(), after.ModTime())
}
