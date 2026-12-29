//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/internal/e2ebazel"
)

const cleanPackageBuild = `load("@rules_go//go:def.bzl", "go_library", "go_test")

go_library(
    name = "clean",
    srcs = ["clean.go"],
    importpath = "github.com/example/go-repo/clean",
    visibility = ["//visibility:public"],
)

go_test(
    name = "clean_test",
    srcs = ["clean_test.go"],
    embed = [":clean"],
)
`

const cleanPackageSource = `// Package clean has nothing to report.
package clean

// Add returns the sum of a and b.
func Add(a, b int) int { return a + b }
`

const cleanPackageTest = `package clean

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("1 + 2 is 3")
	}
}
`

const brokenPackageBuild = `load("@rules_go//go:def.bzl", "go_library")

go_library(
    name = "broken",
    srcs = ["broken.go"],
    importpath = "github.com/example/go-repo/broken",
    tags = ["manual"],
    visibility = ["//visibility:public"],
)
`

const brokenPackageSource = "package broken\n\nfunc Broken( {\n"

const slowPackageBuild = `load("@rules_go//go:def.bzl", "go_test")

go_test(
    name = "slow_test",
    srcs = ["slow_test.go"],
    tags = ["manual"],
)
`

const slowPackageSource = `package slow

import (
	"testing"
	"time"
)

func TestSlow(t *testing.T) {
	time.Sleep(10 * time.Minute)
}
`

var (
	sharedOnce sync.Once
	sharedDir  string
	sharedErr  error
)

var (
	bazelRuns = e2ebazel.New(e2ebazel.DefaultLimit)
	diskCache *e2ebazel.DiskCache
)

func TestMain(m *testing.M) {
	os.Exit(runSuite(m))
}

func runSuite(m *testing.M) int {
	cache, err := e2ebazel.NewDiskCache()
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		return 1
	}
	diskCache = cache
	code := m.Run()
	if sharedDir != "" {
		if err := bazelRuns.Expunge(sharedDir, sharedDir); err != nil {
			fmt.Fprintln(os.Stderr, "FAIL:", err)
			code = 1
		}
		if err := os.RemoveAll(sharedDir); err != nil {
			fmt.Fprintln(os.Stderr, "FAIL: remove the shared workspace:", err)
			code = 1
		}
	}
	if err := cache.Remove(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		code = 1
	}
	return code
}

func sharedWorkspace(t *testing.T) string {
	t.Helper()
	sharedOnce.Do(func() { sharedDir, sharedErr = buildSharedWorkspace(t) })
	require.NoError(t, sharedErr)
	return sharedDir
}

func buildSharedWorkspace(t *testing.T) (string, error) {
	t.Helper()
	root := projectRoot(t)
	digest := sha256.Sum256([]byte(root))
	dir, err := e2ebazel.PrivateFolder("gavel-e2e-cli-" + hex.EncodeToString(digest[:6]))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(dir); err == nil {
		if err := bazelRuns.Expunge(dir, dir); err != nil {
			return "", fmt.Errorf("what a previous run left in %s: %w", dir, err)
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	source := examplesGoRepo(t)
	err = filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return os.Mkdir(dir, 0o700)
		}
		if strings.HasPrefix(entry.Name(), "bazel-") || relative == filepath.Join(".gavel", "baseline") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		destination := filepath.Join(dir, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	})
	if err != nil {
		return "", err
	}
	if err := diskCache.Use(dir); err != nil {
		return "", err
	}
	for relative, content := range map[string]string{
		"clean/BUILD.bazel":   cleanPackageBuild,
		"clean/clean.go":      cleanPackageSource,
		"clean/clean_test.go": cleanPackageTest,
		"broken/BUILD.bazel":  brokenPackageBuild,
		"broken/broken.go":    brokenPackageSource,
		"slow/BUILD.bazel":    slowPackageBuild,
		"slow/slow_test.go":   slowPackageSource,
		"docs/notes.txt":      "nobody reads this\n",
	} {
		path := filepath.Join(dir, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func usableWorkspace(t *testing.T) string {
	t.Helper()
	dir := sharedWorkspace(t)
	forgetWhatARunWrites := func() {
		require.NoError(t, os.RemoveAll(filepath.Join(dir, ".gavel", "baseline")))
		require.NoError(t, os.RemoveAll(filepath.Join(dir, ".gavel", "results")))
	}
	forgetWhatARunWrites()
	t.Cleanup(forgetWhatARunWrites)
	return dir
}

func declared(t *testing.T, name, yaml string) string {
	t.Helper()
	dir := filepath.Join(sharedWorkspace(t), ".gavel-e2e-configs")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	path := filepath.Join(dir, name+".yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o644))
	return path
}

func changedFile(t *testing.T, workspace, relative, content string) {
	t.Helper()
	path := filepath.Join(workspace, relative)
	before, readErr := os.ReadFile(path)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	t.Cleanup(func() {
		if readErr != nil {
			require.NoError(t, os.Remove(path))
			return
		}
		require.NoError(t, os.WriteFile(path, before, 0o644))
	})
}

func appendedToFile(t *testing.T, workspace, relative, extra string) {
	t.Helper()
	before, err := os.ReadFile(filepath.Join(workspace, relative))
	require.NoError(t, err)
	changedFile(t, workspace, relative, string(before)+extra)
}

func runBazel(t *testing.T, workspace string, args ...string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bazel", args...)
	cmd.Dir = workspace
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		return output.String(), exitErr.ExitCode()
	}
	require.NoError(t, err, "bazel %s", strings.Join(args, " "))
	return output.String(), 0
}

func projectGate(name, pattern, tooling string) string {
	return fmt.Sprintf(`    - name: %s
      pattern: %s
      tooling:
        %s
      quality_gate:
        findings:
            max_error: 100000
            max_warning: 100000
`, name, pattern, tooling)
}

func declaration(projects ...string) string {
	return "name: example-go-repo\nprojects:\n" + strings.Join(projects, "")
}
