package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var lookPathFunc = exec.LookPath

var (
	terminalColour  = regexp.MustCompile("\x1b\\[[0-9;]*m")
	thresholdNotMet = regexp.MustCompile(`(?m)^ERROR: (Coverage for|Uncovered) (lines|functions|statements|branches) \([^)]*\) (does not meet|exceed) .*threshold`)
)

const (
	vitestExitTestsFailed = 1
	vitestTailLines       = 20
)

type JSCoverageRun struct {
	Data    []byte
	Tests   TestOutcome
	Warning error
}

type vitestReport struct {
	NumFailedTests      int `json:"numFailedTests"`
	NumFailedTestSuites int `json:"numFailedTestSuites"`
	NumTotalTests       int `json:"numTotalTests"`
	NumTotalTestSuites  int `json:"numTotalTestSuites"`
}

func RunJSCoverage(ctx context.Context, workspace, targetPattern string, log *slog.Logger) (JSCoverageRun, error) {
	return runJSCoverage(ctx, &ExecRunner{}, workspace, targetPattern, log)
}

func runJSCoverage(ctx context.Context, cmd CommandRunner, workspace, targetPattern string, log *slog.Logger) (JSCoverageRun, error) {
	projectDir := resolveProjectDir(workspace, targetPattern)
	if projectDir == "" || !usesVitest(workspace, projectDir) {
		return JSCoverageRun{}, nil
	}

	npx, err := lookPathFunc("npx")
	if err != nil {
		log.WarnContext(ctx, "vitest was not run", "detail", "npx not found: "+err.Error())
		return JSCoverageRun{Tests: TestsIncomplete, Warning: fmt.Errorf("npx not found: %w", err)}, nil
	}

	scratch, err := os.MkdirTemp("", "gavel-jscoverage-*")
	if err != nil {
		return JSCoverageRun{}, fmt.Errorf("create vitest scratch dir: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(scratch); err != nil {
			log.Warn("failed to remove vitest scratch dir", "path", scratch, "error", err)
		}
	}()
	coverageDir := filepath.Join(scratch, "coverage")
	reportPath := filepath.Join(scratch, "results.json")

	args := []string{
		"vitest", "run",
		"--reporter=default",
		"--reporter=json",
		"--outputFile.json=" + reportPath,
		"--coverage.enabled",
		"--coverage.provider=v8",
		"--coverage.reporter=lcov",
		"--coverage.reportOnFailure",
		"--coverage.reportsDirectory=" + coverageDir,
	}

	stdout, stderr, runErr := cmd.Run(ctx, projectDir, npx, args...)
	if ctx.Err() != nil {
		return JSCoverageRun{}, fmt.Errorf("run vitest: %w", ctx.Err())
	}
	output := string(stdout) + string(stderr)

	run := JSCoverageRun{Data: inWorkspaceNames(readCoverage(coverageDir), workspace, projectDir)}
	run.Tests, run.Warning = vitestOutcome(runErr, reportPath, output, onlyThresholdsFailed(output, string(stderr)))
	if run.Tests == TestsFailed || run.Tests == TestsIncomplete {
		log.WarnContext(ctx, "vitest did not pass", "outcome", outcomeName(run.Tests), "detail", lastLines(output, vitestTailLines)+describe(runErr))
	}
	return run, nil
}

func onlyThresholdsFailed(output, stderr string) bool {
	return thresholdNotMet.MatchString(terminalColour.ReplaceAllString(stderr, "")) && !strings.Contains(output, "Unhandled Error")
}

func vitestOutcome(runErr error, reportPath, output string, onlyThresholds bool) (TestOutcome, error) {
	if runErr == nil {
		return TestsPassed, nil
	}
	var exit interface{ ExitCode() int }
	if !errors.As(runErr, &exit) || exit.ExitCode() != vitestExitTestsFailed {
		return TestsIncomplete, fmt.Errorf("vitest did not finish: %w", runErr)
	}

	report, err := readVitestReport(reportPath)
	if err != nil {
		if strings.Contains(output, "No test files found") {
			return TestsNotRun, ErrCoverageNoTests
		}
		return TestsIncomplete, fmt.Errorf("vitest failed and left no readable report: %w", err)
	}
	switch {
	case report.NumFailedTests > 0 || report.NumFailedTestSuites > 0:
		return TestsFailed, ErrCoverageTestsFailed
	case report.NumTotalTests == 0 && report.NumTotalTestSuites == 0:
		return TestsNotRun, ErrCoverageNoTests
	case onlyThresholds:
		return TestsPassed, nil
	}
	return TestsFailed, ErrCoverageTestsFailed
}

func readVitestReport(path string) (vitestReport, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return vitestReport{}, fmt.Errorf("read vitest report: %w", err)
	}
	var report vitestReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return vitestReport{}, fmt.Errorf("parse vitest report: %w", err)
	}
	return report, nil
}

func readCoverage(coverageDir string) []byte {
	data, err := os.ReadFile(filepath.Join(coverageDir, "lcov.info"))
	if err != nil || len(data) == 0 {
		return nil
	}
	return data
}

func inWorkspaceNames(data []byte, workspace, projectDir string) []byte {
	if len(data) == 0 {
		return data
	}
	roots := []string{filepath.Clean(workspace)}
	if resolved, err := filepath.EvalSymlinks(workspace); err == nil && resolved != roots[0] {
		roots = append(roots, resolved)
	}
	lines := strings.Split(string(data), "\n")
	for index, line := range lines {
		name, isFile := strings.CutPrefix(line, "SF:")
		if !isFile {
			continue
		}
		lines[index] = "SF:" + workspaceName(name, roots, projectDir)
	}
	return []byte(strings.Join(lines, "\n"))
}

func workspaceName(name string, roots []string, projectDir string) string {
	located := name
	if !filepath.IsAbs(located) {
		located = filepath.Join(projectDir, filepath.FromSlash(located))
	}
	for _, root := range roots {
		relative, err := filepath.Rel(root, located)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(relative)
		}
	}
	return name
}

func lastLines(output string, count int) string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}

func describe(err error) string {
	if err == nil {
		return ""
	}
	return "\n" + err.Error()
}

func outcomeName(outcome TestOutcome) string {
	if outcome == TestsFailed {
		return "failed"
	}
	return "incomplete"
}

func usesVitest(workspace, projectDir string) bool {
	workspace = filepath.Clean(workspace)
	for dir := filepath.Clean(projectDir); ; dir = filepath.Dir(dir) {
		if declaresVitest(dir) || fileExists(filepath.Join(dir, "node_modules", ".bin", "vitest")) {
			return true
		}
		if dir == workspace || dir == filepath.Dir(dir) || !strings.HasPrefix(dir, workspace) {
			return false
		}
	}
}

func declaresVitest(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var manifest struct {
		Dependencies    map[string]json.RawMessage `json:"dependencies"`
		DevDependencies map[string]json.RawMessage `json:"devDependencies"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return false
	}
	_, prod := manifest.Dependencies["vitest"]
	_, dev := manifest.DevDependencies["vitest"]
	return prod || dev
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func resolveProjectDir(workspace, targetPattern string) string {
	pattern := strings.TrimPrefix(targetPattern, "//")
	pattern = strings.TrimSuffix(pattern, "...")
	pattern = strings.TrimSuffix(pattern, "/")
	pattern = strings.TrimSuffix(pattern, ":")
	if pattern == "" {
		return workspace
	}
	return filepath.Join(workspace, pattern)
}
