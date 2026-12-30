package promises_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func featureOf(ids ...string) string {
	var out strings.Builder
	out.WriteString("feature: \"a feature\"\nfor: \"someone\"\npromises:\n")
	for _, identifier := range ids {
		fmt.Fprintf(&out, "  - id: %s\n    says: \"it says\"\n    weight: normal\n    check: \"it checks\"\n    source: \"docs/x.md\"\n", identifier)
	}
	return out.String()
}

func namesOf(ids ...string) string {
	var out strings.Builder
	for _, identifier := range ids {
		fmt.Fprintf(&out, "- %s\n", identifier)
	}
	return out.String()
}

func cleanFiles() map[string]string {
	return map[string]string{
		"promises/list/lint.yml":  featureOf("lint-01", "lint-02", "lint-03"),
		"promises/list/judge.yml": featureOf("judge-01", "judge-02"),
		"promises/broken.yml":     namesOf("lint-03"),
		"promises/untested.yml":   namesOf("judge-02"),
	}
}

func with(files map[string]string, changes map[string]string) map[string]string {
	out := map[string]string{}
	for name, content := range files {
		out[name] = content
	}
	for name, content := range changes {
		out[name] = content
	}
	return out
}

func writeRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, files)
	return root
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
	out, err := exec.CommandContext(t.Context(), "git", full...).CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	writeFiles(t, root, files)
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "x", "--allow-empty")
	return git(t, root, "rev-parse", "HEAD")
}

func newGitRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	git(t, root, "init", "-q")
	return root
}
