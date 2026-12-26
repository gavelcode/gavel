//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bazelrunfiles "github.com/bazelbuild/rules_go/go/tools/bazel"
	"github.com/stretchr/testify/require"
)

const commandTimeout = 300 * time.Second

func projectRoot(t *testing.T) string {
	t.Helper()

	if dir := os.Getenv("BUILD_WORKSPACE_DIRECTORY"); dir != "" {
		return dir
	}

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		if _, err := os.Stat(filepath.Join(dir, "MODULE.bazel")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find project root (no MODULE.bazel found walking up from cwd)")
		}
		dir = parent
	}
}

func gavelBinary(t *testing.T) string {
	t.Helper()

	if bin := os.Getenv("GAVEL_BINARY"); bin != "" {
		if _, err := os.Stat(bin); err == nil {
			return bin
		}
		t.Skipf("GAVEL_BINARY set to %s but file not found", bin)
	}

	if bin, ok := bazelrunfiles.FindBinary("apps/cli/cmd/gavel", "gavel"); ok {
		return bin
	}

	root := projectRoot(t)
	cmd := exec.Command("bazel", "cquery", "//apps/cli/cmd/gavel", "--output=files")
	cmd.Dir = root
	out, err := cmd.Output()
	if err == nil {
		rel := strings.TrimSpace(string(out))
		bin := filepath.Join(root, rel)
		if _, err := os.Stat(bin); err == nil {
			return bin
		}
	}

	t.Skip("gavel binary not found, run: bazel build //apps/cli/cmd/gavel")
	return ""
}

func examplesGoRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(projectRoot(t), "examples", "go-repo")
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("examples/go-repo not found at %s", dir)
	}
	return dir
}

type gavelResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

func runGavel(t *testing.T, args ...string) gavelResult {
	t.Helper()
	return runGavelInDir(t, examplesGoRepo(t), args...)
}

func runGavelInDir(t *testing.T, dir string, args ...string) gavelResult {
	t.Helper()

	bin := gavelBinary(t)
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	t.Cleanup(cancel)

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "BUILD_WORKSPACE_DIRECTORY=") {
			env = append(env, e)
		}
	}
	cmd.Env = append(env, "GAVEL_LOG_LEVEL=error")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			t.Fatalf("failed to run gavel binary: %v", err)
		}
	}

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("gavel %s: exit code %d\nstdout (the end): %s\nstderr (the end): %s",
				strings.Join(args, " "), exitCode, lastOf(stdout.String()), lastOf(stderr.String()))
		}
	})

	return gavelResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
	}
}

func lastOf(output string) string {
	const shownBytes = 4000
	if len(output) <= shownBytes {
		return output
	}
	return output[len(output)-shownBytes:]
}

func runGavelJSON(t *testing.T, args ...string) map[string]any {
	t.Helper()
	result := runGavel(t, args...)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &parsed),
		"expected valid JSON in stdout, got:\n%s\nstderr:\n%s", result.Stdout, result.Stderr)
	return parsed
}

func cleanWorkspace(t *testing.T) {
	t.Helper()

	root := projectRoot(t)

	checkoutRoot := exec.Command("git", "checkout", "--", ".gavel/", "BUILD.bazel")
	checkoutRoot.Dir = root
	if out, err := checkoutRoot.CombinedOutput(); err != nil {
		t.Logf("warning: git checkout root failed: %v\n%s", err, out)
	}

	workspace := filepath.Join("examples", "go-repo")

	checkout := exec.Command("git", "checkout", "--", workspace)
	checkout.Dir = root
	if out, err := checkout.CombinedOutput(); err != nil {
		t.Logf("warning: git checkout failed: %v\n%s", err, out)
	}

	baselineDir := filepath.Join(workspace, ".gavel", "baseline")
	clean := exec.Command("git", "clean", "-fd", baselineDir)
	clean.Dir = root
	if out, err := clean.CombinedOutput(); err != nil {
		t.Logf("warning: git clean failed: %v\n%s", err, out)
	}
}
