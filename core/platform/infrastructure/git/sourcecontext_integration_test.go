package git_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/git"
)

func TestCommitSHAReturnsValidHex(t *testing.T) {
	dir := initGitRepo(t)
	sc := git.NewSourceContext()

	sha, err := sc.CommitSHA(context.Background(), dir)

	require.NoError(t, err)
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{40}$`), sha)
}

func TestBranchReturnsNonEmpty(t *testing.T) {
	dir := initGitRepo(t)
	sc := git.NewSourceContext()

	branch, err := sc.Branch(context.Background(), dir)

	require.NoError(t, err)
	assert.NotEmpty(t, branch)
}

func TestCommitAndBranchAreThoseOfTheWorkspaceNotOfTheCurrentDirectory(t *testing.T) {
	dir := initGitRepo(t)
	gitRun(t, dir, "checkout", "-b", "feature/other")
	sc := git.NewSourceContext()

	branch, err := sc.Branch(context.Background(), dir)
	require.NoError(t, err)
	sha, err := sc.CommitSHA(context.Background(), dir)
	require.NoError(t, err)

	assert.Equal(t, "feature/other", branch)
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{40}$`), sha)
}

func TestCommitSHAReturnsErrorOnNonGitDir(t *testing.T) {
	skipIfNoGit(t)
	sc := git.NewSourceContext()

	_, err := sc.CommitSHA(context.Background(), t.TempDir())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "is not a git repository")
}

func TestBranchReturnsErrorOnNonGitDir(t *testing.T) {
	skipIfNoGit(t)
	sc := git.NewSourceContext()

	_, err := sc.Branch(context.Background(), t.TempDir())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "is not a git repository")
}

func TestChangedLinesIntegration(t *testing.T) {
	skipIfNoGit(t)
	dir := t.TempDir()
	gitRun(t, dir, "init")
	gitRun(t, dir, "checkout", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.txt"), []byte("line1\n"), 0644))
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "initial")

	gitRun(t, dir, "checkout", "-b", "feature")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.txt"), []byte("line1\nline2\nline3\n"), 0644))
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "add lines")

	sc := git.NewSourceContext()
	changed, err := sc.ChangedLines(context.Background(), dir, "main")

	require.NoError(t, err)
	assert.Contains(t, changed, "file.txt")
	assert.Equal(t, []int{2, 3}, changed["file.txt"])
}

func TestChangedLinesErrorOnInvalidBaseRef(t *testing.T) {
	dir := initGitRepo(t)

	sc := git.NewSourceContext()
	_, err := sc.ChangedLines(context.Background(), dir, "nonexistent-ref")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "git merge-base")
}

func skipIfNoGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found in PATH")
	}
}

func initGitRepo(t *testing.T) string {
	t.Helper()
	skipIfNoGit(t)
	dir := t.TempDir()
	gitRun(t, dir, "init")
	gitRun(t, dir, "checkout", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.txt"), []byte("initial\n"), 0644))
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "initial")
	return dir
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@test.com",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@test.com",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}

func TestWhenTheTimeRunsOutWhileGitIsAskedTheTimeIsBlamedNotTheRepository(t *testing.T) {
	dir := initGitRepo(t)
	gitSource := git.NewSourceContext()
	expired, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-expired.Done()

	_, commitErr := gitSource.CommitSHA(expired, dir)
	_, branchErr := gitSource.Branch(expired, dir)

	for _, err := range []error{commitErr, branchErr} {
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Contains(t, err.Error(), "--timeout")
		assert.NotContains(t, err.Error(), "--commit")
		assert.NotContains(t, err.Error(), "--branch")
	}
}

func TestWithoutARepositoryTheErrorSaysWhatIsMissingAndHowToGoOn(t *testing.T) {
	dir := t.TempDir()
	sc := git.NewSourceContext()

	_, commitErr := sc.CommitSHA(context.Background(), dir)
	_, branchErr := sc.Branch(context.Background(), dir)

	require.Error(t, commitErr)
	assert.Contains(t, commitErr.Error(), "is not a git repository")
	assert.Contains(t, commitErr.Error(), "--commit")
	assert.NotContains(t, commitErr.Error(), "exit status")
	require.Error(t, branchErr)
	assert.Contains(t, branchErr.Error(), "is not a git repository")
	assert.Contains(t, branchErr.Error(), "--branch")
}

func TestARepositoryWithoutCommitsSaysSo(t *testing.T) {
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	sc := git.NewSourceContext()

	_, err := sc.CommitSHA(context.Background(), dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no commits")
	assert.Contains(t, err.Error(), "--commit")
	assert.NotContains(t, err.Error(), "exit status")
}
