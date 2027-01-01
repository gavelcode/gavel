//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const judgeSceneModule = "github.com/example/go-repo/"

type judgePromiseNote struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

type judgePromiseRuling struct {
	Subtype   string `json:"subtype"`
	State     string `json:"state"`
	Detail    string `json:"detail"`
	Passed    bool   `json:"passed"`
	Evaluated bool   `json:"evaluated"`
}

type judgePromiseFinding struct {
	Severity string `json:"severity"`
	FilePath string `json:"file_path"`
	Line     int    `json:"line"`
}

type judgePromiseViolation struct {
	Rule      string `json:"rule"`
	SourcePkg string `json:"source_pkg"`
	TargetPkg string `json:"target_pkg"`
	Message   string `json:"message"`
}

type judgePromiseDelta struct {
	NewCount            int    `json:"new_count"`
	FixedCount          *int   `json:"fixed_count"`
	ExistingCount       int    `json:"existing_count"`
	FixedUnknownBecause string `json:"fixed_unknown_because"`
}

type judgePromiseProject struct {
	Name               string                  `json:"name"`
	Verdict            string                  `json:"verdict"`
	GateFrom           string                  `json:"gate_from"`
	CommitSHA          string                  `json:"commit_sha"`
	Branch             string                  `json:"branch"`
	NotJudged          string                  `json:"not_judged"`
	FindingsCount      *int                    `json:"findings_count"`
	ViolationsCount    *int                    `json:"violations_count"`
	CoveragePercent    *float64                `json:"coverage_percent"`
	NobodyLooked       bool                    `json:"nobody_looked"`
	AnalysisIncomplete bool                    `json:"analysis_incomplete"`
	Notes              []judgePromiseNote      `json:"notes"`
	Rulings            []judgePromiseRuling    `json:"rulings"`
	Findings           []judgePromiseFinding   `json:"findings"`
	Violations         []judgePromiseViolation `json:"violations"`
	Delta              *judgePromiseDelta      `json:"delta"`
}

func (project judgePromiseProject) ruling(subtype string) judgePromiseRuling {
	for _, ruling := range project.Rulings {
		if ruling.Subtype == subtype {
			return ruling
		}
	}
	return judgePromiseRuling{}
}

func (project judgePromiseProject) noteWith(code string) (judgePromiseNote, bool) {
	for _, note := range project.Notes {
		if note.Code == code {
			return note, true
		}
	}
	return judgePromiseNote{}, false
}

func (project judgePromiseProject) findingLocations() []string {
	var places []string
	for _, finding := range project.Findings {
		places = append(places, fmt.Sprintf("%s:%d", finding.FilePath, finding.Line))
	}
	return places
}

type judgePromiseAnswer struct {
	Projects []judgePromiseProject `json:"projects"`
}

func (answer judgePromiseAnswer) named(t *testing.T, name string) judgePromiseProject {
	t.Helper()
	for _, project := range answer.Projects {
		if project.Name == name {
			return project
		}
	}
	t.Fatalf("the answer has no project %q: %+v", name, answer.Projects)
	return judgePromiseProject{}
}

func (answer judgePromiseAnswer) names() []string {
	var names []string
	for _, project := range answer.Projects {
		names = append(names, project.Name)
	}
	return names
}

func judgePromiseDecoded(t *testing.T, result gavelResult) judgePromiseAnswer {
	t.Helper()
	var answer judgePromiseAnswer
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &answer), "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	return answer
}

func judgeLines(lines ...string) string {
	var text strings.Builder
	for _, line := range lines {
		text.WriteString("        " + line + "\n")
	}
	return text.String()
}

func judgeProject(name, pattern, tooling, gate string, extra ...string) string {
	var text strings.Builder
	fmt.Fprintf(&text, "    - name: %s\n      pattern: %s\n", name, pattern)
	for _, line := range extra {
		text.WriteString("      " + line + "\n")
	}
	fmt.Fprintf(&text, "      tooling:\n        %s\n", tooling)
	if gate != "" {
		text.WriteString("      quality_gate:\n" + gate)
	}
	return text.String()
}

func judgeWith(t *testing.T, workspace, config string, flags ...string) gavelResult {
	t.Helper()
	args := append([]string{"judge", "--config=" + config, "--commit=c1", "--branch=main"}, flags...)
	return runGavelInDir(t, workspace, args...)
}

func judgeAnswer(t *testing.T, workspace, config string, flags ...string) (judgePromiseAnswer, gavelResult) {
	t.Helper()
	result := judgeWith(t, workspace, config, append(flags, "--json")...)
	return judgePromiseDecoded(t, result), result
}

func judgeOnly(t *testing.T, answer judgePromiseAnswer) judgePromiseProject {
	t.Helper()
	require.Len(t, answer.Projects, 1)
	return answer.Projects[0]
}

func judgeTreeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		files[relative] = string(data)
		return err
	})
	if os.IsNotExist(err) {
		return files
	}
	require.NoError(t, err)
	return files
}

func withoutResults(tree map[string]string) map[string]string {
	kept := map[string]string{}
	for path, content := range tree {
		if !strings.HasPrefix(path, "results") {
			kept[path] = content
		}
	}
	return kept
}

func judgeNothingIn(t *testing.T, workspace string, folders ...string) {
	t.Helper()
	for _, folder := range folders {
		if folder == "results" {
			assert.Empty(t, keysOf(storedVerdictsOf(t, workspace)), "a verdict was written in .gavel/results")
			continue
		}
		_, err := os.Stat(filepath.Join(workspace, ".gavel", folder))
		assert.ErrorIs(t, err, os.ErrNotExist, ".gavel/%s was written", folder)
	}
}

func judgeVerdictFile(t *testing.T, workspace, project string) judgePromiseProject {
	t.Helper()
	var saved judgePromiseProject
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(workspace, ".gavel", "results", project, "verdict.json")), &saved))
	return saved
}

func judgeSceneBuild(dir string, sources []string, withTest bool, deps ...string) string {
	name := filepath.Base(dir)
	quoted := make([]string, len(sources))
	for position, source := range sources {
		quoted[position] = fmt.Sprintf("%q", source)
	}
	build := fmt.Sprintf(`load("@rules_go//go:def.bzl", "go_library", "go_test")

go_library(
    name = %q,
    srcs = [%s],
    importpath = %q,
    visibility = ["//visibility:public"],
`, name, strings.Join(quoted, ", "), judgeSceneModule+dir)
	if len(deps) > 0 {
		build += fmt.Sprintf("    deps = [%s],\n", strings.Join(quotedAll(deps), ", "))
	}
	build += ")\n"
	if withTest {
		build += fmt.Sprintf(`
go_test(
    name = "%[1]s_test",
    srcs = ["%[1]s_test.go"],
    embed = [":%[1]s"],
)
`, name)
	}
	return build
}

func quotedAll(values []string) []string {
	quoted := make([]string, len(values))
	for position, value := range values {
		quoted[position] = fmt.Sprintf("%q", value)
	}
	return quoted
}

func judgeCleanSource(pkg string) string {
	return strings.ReplaceAll(cleanPackageSource, "clean", pkg)
}

func judgeCleanTest(pkg string) string {
	return strings.ReplaceAll(cleanPackageTest, "package clean", "package "+pkg)
}

func judgeErrorSource(pkg string) string {
	return strings.ReplaceAll(sourceWithOneError, "clean", pkg)
}

func judgeScenePackage(t *testing.T, workspace, dir, source, testSource string) {
	t.Helper()
	name := filepath.Base(dir)
	sources := []string{name + ".go"}
	createdFile(t, workspace, filepath.Join(dir, "BUILD.bazel"), judgeSceneBuild(dir, sources, testSource != ""))
	createdFile(t, workspace, filepath.Join(dir, name+".go"), source)
	if testSource != "" {
		createdFile(t, workspace, filepath.Join(dir, name+"_test.go"), testSource)
	}
}

func judgeStatements(count int) string {
	return "\tx := 1\n" + strings.Repeat("\tx++\n", count) + "\treturn x\n"
}

func judgeCoverageSource(pkg string, covered, uncovered int) string {
	return fmt.Sprintf("// Package %s is measured.\npackage %s\n\n// C is covered.\nfunc C() int {\n%s}\n\n// U is not.\nfunc U() int {\n%s}\n",
		pkg, pkg, judgeStatements(covered), judgeStatements(uncovered))
}

func judgeCoverageTest(pkg string) string {
	return fmt.Sprintf("package %s\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) {\n\tif C() == 0 {\n\t\tt.Fatal(\"c\")\n\t}\n}\n", pkg)
}

func judgeTenErrorsSource() string {
	calls := []string{
		`os.Remove("x")`, `os.RemoveAll("x")`, `os.Chdir("x")`, `os.Setenv("a", "b")`, `os.Unsetenv("a")`,
		`os.Rename("a", "b")`, `os.Link("a", "b")`, `os.Symlink("a", "b")`, `os.Truncate("x", 0)`, `os.Chown("x", 0, 0)`,
	}
	var body strings.Builder
	for _, call := range calls {
		body.WriteString("\t" + call + "\n")
	}
	return "// Package clean has ten unchecked errors.\npackage clean\n\nimport \"os\"\n\n// Add removes files and returns the sum of a and b.\nfunc Add(a, b int) int {\n" + body.String() + "\treturn a + b\n}\n"
}

func judgeThreeErrorsSource() string {
	return "// Package clean has three unchecked errors.\npackage clean\n\nimport \"os\"\n\n// Add removes files and returns the sum of a and b.\nfunc Add(a, b int) int {\n\tos.Remove(\"x\")\n\tos.RemoveAll(\"x\")\n\tos.Chdir(\"x\")\n\treturn a + b\n}\n"
}

func judgeGit(t *testing.T, workspace string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.email=e2e@example.test", "-c", "user.name=e2e", "-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = workspace
	output, err := command.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), output)
	return string(output)
}

func judgeRepository(t *testing.T, workspace string) {
	t.Helper()
	changedFile(t, workspace, ".gitignore", "bazel-*\n.gavel/results/\n.gavel/baseline/\n.gavel-e2e-configs/\n")
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(filepath.Join(workspace, ".git"))) })
	judgeGit(t, workspace, "init", "-q", "-b", "main")
	judgeGit(t, workspace, "add", "-A")
	judgeGit(t, workspace, "commit", "-q", "-m", "base")
}

func judgeTouchedConfigs(t *testing.T, workspace string) {
	t.Helper()
	for _, relative := range []string{".gavel/gavel.yaml", ".gavel/gavel.MODULE.bazel", ".gavel/gavel.bazelrc", "MODULE.bazel", ".bazelrc"} {
		changedFile(t, workspace, relative, string(mustRead(t, filepath.Join(workspace, relative))))
	}
}

type judgePromiseSpy struct {
	server *httptest.Server
	mutex  sync.Mutex
	seen   []string
}

func startJudgeSpy(t *testing.T) *judgePromiseSpy {
	t.Helper()
	spy := &judgePromiseSpy{}
	spy.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		spy.mutex.Lock()
		spy.seen = append(spy.seen, request.Method+" "+request.Host+request.URL.Path)
		spy.mutex.Unlock()
		http.Error(writer, "no network here", http.StatusBadGateway)
	}))
	t.Cleanup(spy.server.Close)
	return spy
}

func (spy *judgePromiseSpy) requests() []string {
	spy.mutex.Lock()
	defer spy.mutex.Unlock()
	return append([]string(nil), spy.seen...)
}

func (spy *judgePromiseSpy) environment() []string {
	return []string{
		"HTTP_PROXY=" + spy.server.URL, "HTTPS_PROXY=" + spy.server.URL,
		"http_proxy=" + spy.server.URL, "https_proxy=" + spy.server.URL,
		"NO_PROXY=", "no_proxy=",
	}
}

type judgePromiseSarif struct {
	Runs []struct {
		Tool struct {
			Driver struct {
				Name string `json:"name"`
			} `json:"driver"`
		} `json:"tool"`
		Invocations []struct {
			ExecutionSuccessful bool `json:"executionSuccessful"`
		} `json:"invocations"`
		Results []struct {
			Locations []struct {
				PhysicalLocation struct {
					ArtifactLocation struct {
						URI string `json:"uri"`
					} `json:"artifactLocation"`
					Region struct {
						StartLine int `json:"startLine"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
		} `json:"results"`
	} `json:"runs"`
}

func judgeSarifOf(t *testing.T, path string) judgePromiseSarif {
	t.Helper()
	var document judgePromiseSarif
	require.NoError(t, json.Unmarshal(mustRead(t, path), &document))
	return document
}

func (document judgePromiseSarif) locations() []string {
	var places []string
	for _, run := range document.Runs {
		for _, result := range run.Results {
			for _, location := range result.Locations {
				places = append(places, fmt.Sprintf("%s:%d", location.PhysicalLocation.ArtifactLocation.URI, location.PhysicalLocation.Region.StartLine))
			}
		}
	}
	return places
}

func (document judgePromiseSarif) failedTools() []string {
	var failed []string
	for _, run := range document.Runs {
		for _, invocation := range run.Invocations {
			if !invocation.ExecutionSuccessful {
				failed = append(failed, run.Tool.Driver.Name)
			}
		}
	}
	return failed
}

func judgeAssertOneDocument(t *testing.T, stdout, name string) {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(stdout))
	var document map[string]any
	require.NoError(t, decoder.Decode(&document), "%s: %s", name, stdout)
	assert.False(t, decoder.More(), "%s: nothing follows the document", name)
}

var judgeCoverageFigure = regexp.MustCompile(`[0-9.]+% coverage`)

func TestJudgePromises(t *testing.T) {
	t.Run("judge-01, judge-22, judge-24 and judge-26 the exit code follows every project, the verdict file is written, and --project judges one", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "second", judgeCleanSource("second"), judgeCleanTest("second"))
		config := declared(t, "judge01", declaration(
			judgeProject("first", "//clean/...", goTools, strictFindingsGate),
			judgeProject("second", "//second/...", goTools, strictFindingsGate),
		))

		allClean, allCleanRun := judgeAnswer(t, workspace, config)
		assert.Equal(t, 0, allCleanRun.ExitCode, "stdout: %s\nstderr: %s", allCleanRun.Stdout, allCleanRun.Stderr)
		assert.Equal(t, "pass", allClean.named(t, "first").Verdict)
		assert.Equal(t, "pass", allClean.named(t, "second").Verdict)
		judgeAssertOneDocument(t, allCleanRun.Stdout, "a run that passes")

		changedFile(t, workspace, "second/second.go", judgeErrorSource("second"))
		require.NoError(t, os.RemoveAll(filepath.Join(workspace, ".gavel", "results")))
		oneBroken, oneBrokenRun := judgeAnswer(t, workspace, config)
		assert.Equal(t, 1, oneBrokenRun.ExitCode, "stdout: %s\nstderr: %s", oneBrokenRun.Stdout, oneBrokenRun.Stderr)
		assert.Equal(t, "pass", oneBroken.named(t, "first").Verdict)
		assert.Equal(t, "fail", oneBroken.named(t, "second").Verdict)
		judgeAssertOneDocument(t, oneBrokenRun.Stdout, "a run that fails")
		saved := judgeVerdictFile(t, workspace, "second")
		assert.Equal(t, "fail", saved.Verdict)
		assert.Equal(t, "c1", saved.CommitSHA)
		assert.Equal(t, "pass", judgeVerdictFile(t, workspace, "first").Verdict)

		verdictPath := filepath.Join(workspace, ".gavel", "results", "second", "verdict.json")
		verdictBefore := mustRead(t, verdictPath)
		verdictInfo, err := os.Stat(verdictPath)
		require.NoError(t, err)
		baselineBefore := baselineFilesOf(t, workspace, "second")
		changedFile(t, workspace, "second/second.go", judgeCleanSource("second"))
		onlyFirst := judgeWith(t, workspace, config, "--project=first")
		assert.Equal(t, 0, onlyFirst.ExitCode, "stdout: %s\nstderr: %s", onlyFirst.Stdout, onlyFirst.Stderr)
		assert.Contains(t, onlyFirst.Stdout, "▸ first")
		assert.NotContains(t, onlyFirst.Stdout, "second")
		verdictAfter, err := os.Stat(verdictPath)
		require.NoError(t, err)
		assert.Equal(t, string(verdictBefore), string(mustRead(t, verdictPath)))
		assert.Equal(t, verdictInfo.ModTime(), verdictAfter.ModTime())
		assert.Equal(t, baselineBefore, baselineFilesOf(t, workspace, "second"))
	})

	t.Run("judge-02, judge-20 and judge-21 a project that cannot be judged fails and says why, and the others are judged", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge02", declaration(
			judgeProject("judged", "//clean/...", goTools, strictFindingsGate),
			judgeProject("ghost", "//docs/...", goTools, strictFindingsGate),
		))
		const reason = "no target matches //docs/...: check the pattern of the project in gavel.yaml"

		answer, run := judgeAnswer(t, workspace, config, "--no-baseline-update")
		asText := judgeWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		ghost := answer.named(t, "ghost")
		assert.Equal(t, "fail", ghost.Verdict)
		assert.Equal(t, reason, ghost.NotJudged)
		assert.Nil(t, ghost.FindingsCount)
		assert.Nil(t, ghost.ViolationsCount)
		assert.Nil(t, ghost.CoveragePercent)
		judged := answer.named(t, "judged")
		assert.Equal(t, "pass", judged.Verdict)
		require.NotNil(t, judged.FindingsCount)
		assert.Equal(t, 0, *judged.FindingsCount)
		assert.Equal(t, 1, asText.ExitCode)
		assert.Contains(t, asText.Stdout, "Project ghost was not judged: "+reason)
		assert.Contains(t, asText.Stdout, "VERDICT: PASS")
		assert.Contains(t, asText.Stdout, "VERDICT: FAIL — not judged — ghost")
		assert.Equal(t, "pass", judgeVerdictFile(t, workspace, "judged").Verdict)
	})

	t.Run("judge-03 a target that does not build fails the verdict and says what was not analysed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge03", declaration(judgeProject("judge03", "//clean/...", goTools, strictFindingsGate)))

		clean, cleanRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, cleanRun.ExitCode, cleanRun.Stderr)
		require.Equal(t, "pass", judgeOnly(t, clean).Verdict)

		changedFile(t, workspace, "clean/clean.go", sourceThatDoesNotCompile)
		broken, brokenRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, brokenRun.ExitCode)
		project := judgeOnly(t, broken)
		assert.Equal(t, "fail", project.Verdict)
		assert.True(t, project.AnalysisIncomplete)
		assert.Equal(t, "failed", project.ruling("tool_execution").State)
		assert.Equal(t, "bazel: the build failed, so what did not build was not analysed", project.ruling("tool_execution").Detail)
		failed, found := project.noteWith("build_failed")
		require.True(t, found, "notes: %+v", project.Notes)
		assert.Contains(t, failed.Text, "//clean:clean")
		assert.Contains(t, failed.Text, "clean/clean.go:3:14: syntax error")
	})

	t.Run("judge-04 and judge-18 an analyzer that cannot run fails the verdict, and the SARIF file says it failed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge04", declaration(judgeProject("judge04", "//clean/...", goTools, strictFindingsGate)))
		output := filepath.Join(t.TempDir(), "r.sarif")

		working, workingRun := judgeAnswer(t, workspace, config, "--no-baseline-update", "--output-sarif="+output)
		require.Equal(t, 0, workingRun.ExitCode, workingRun.Stderr)
		require.Equal(t, "passed", judgeOnly(t, working).ruling("tool_execution").State)
		workingSarif := judgeSarifOf(t, output)
		require.Contains(t, runNames(workingSarif), "golangci-lint")
		assert.Empty(t, workingSarif.failedTools())

		changedFile(t, workspace, ".golangci.yml", "[[[\n")
		broken, brokenRun := judgeAnswer(t, workspace, config, "--no-baseline-update", "--output-sarif="+output)

		assert.Equal(t, 1, brokenRun.ExitCode, "stdout: %s\nstderr: %s", brokenRun.Stdout, brokenRun.Stderr)
		project := judgeOnly(t, broken)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, "failed", project.ruling("tool_execution").State)
		assert.Equal(t, "golangci-lint: golangci-lint failed to run: exit status 3", project.ruling("tool_execution").Detail)
		assert.Empty(t, project.Findings, "no finding is listed")
		require.NotNil(t, project.FindingsCount)
		assert.Equal(t, 0, *project.FindingsCount)
		brokenSarif := judgeSarifOf(t, output)
		assert.Equal(t, []string{"golangci-lint"}, brokenSarif.failedTools())
		assert.Empty(t, brokenSarif.locations())
	})

	t.Run("judge-06 a selected tool that analysed nothing is named", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeTouchedConfigs(t, workspace)
		goOnly := declared(t, "judge06-go", declaration(judgeProject("judge06", "//clean/...", goTools, strictFindingsGate)))
		withRuff := declared(t, "judge06-ruff", declaration(judgeProject("judge06", "//clean/...", goTools+"\n        python: [ruff]", strictFindingsGate)))

		before, beforeRun := judgeAnswer(t, workspace, goOnly, "--no-baseline-update")
		require.Equal(t, 0, beforeRun.ExitCode, beforeRun.Stderr)
		_, hadNote := judgeOnly(t, before).noteWith("tool_incomplete")
		require.False(t, hadNote)

		initialised := runGavelInDir(t, workspace, "init", "--from="+withRuff)
		require.Equal(t, 0, initialised.ExitCode, "stdout: %s\nstderr: %s", initialised.Stdout, initialised.Stderr)
		answer, run := judgeAnswer(t, workspace, withRuff, "--no-baseline-update")
		asText := judgeWith(t, workspace, withRuff, "--no-baseline-update")

		assert.Equal(t, 1, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		note, found := judgeOnly(t, answer).noteWith("tool_incomplete")
		require.True(t, found, "notes: %+v", judgeOnly(t, answer).Notes)
		assert.Contains(t, note.Text, "ruff analysed only part of the project: analysed nothing in this project")
		assert.Contains(t, asText.Stdout, "ruff analysed only part of the project: analysed nothing in this project")
	})

	t.Run("judge-07 when no analyzer looked at a project the answer says so", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge07", declaration(
			judgeProject("watched", "//clean/...", goTools, strictFindingsGate),
			judgeProject("unwatched", "//clean:all", "{}", strictFindingsGate),
		))

		answer, run := judgeAnswer(t, workspace, config, "--no-baseline-update")
		asText := judgeWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		watched := answer.named(t, "watched")
		assert.False(t, watched.NobodyLooked)
		_, hadNote := watched.noteWith("nobody_looked")
		assert.False(t, hadNote)
		unwatched := answer.named(t, "unwatched")
		assert.True(t, unwatched.NobodyLooked)
		note, found := unwatched.noteWith("nobody_looked")
		require.True(t, found, "notes: %+v", unwatched.Notes)
		assert.Equal(t, "No analyzer looked for findings in unwatched: 0 findings does not mean that the code is clean.", note.Text)
		assert.Contains(t, asText.Stdout, "No analyzer looked for findings in unwatched: 0 findings does not mean that the code is clean.")
		assert.NotContains(t, asText.Stdout, "No analyzer looked for findings in watched")
	})

	t.Run("judge-08 a test that fails fails the verdict and is named", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge08", declaration(judgeProject("judge08", "//clean/...", goTools, strictFindingsGate)))

		passing, passingRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, passingRun.ExitCode, passingRun.Stderr)
		require.Equal(t, "passed", judgeOnly(t, passing).ruling("tests").State)

		changedFile(t, workspace, "clean/clean_test.go", "package clean\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tt.Fatal(\"broken on purpose\")\n}\n")
		failing, failingRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		asText := judgeWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, failingRun.ExitCode, "stdout: %s\nstderr: %s", failingRun.Stdout, failingRun.Stderr)
		project := judgeOnly(t, failing)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, "failed", project.ruling("tests").State)
		assert.Equal(t, "tests failed: //clean:clean_test", project.ruling("tests").Detail)
		assert.Contains(t, asText.Stdout, "VERDICT: FAIL")
		assert.Contains(t, asText.Stdout, "tests: FAIL — tests failed: //clean:clean_test")
	})

	t.Run("judge-09 a report that an earlier build left on disk is not judged", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "group/keep", judgeCleanSource("keep"), judgeCleanTest("keep"))
		judgeScenePackage(t, workspace, "group/stale", judgeErrorSource("stale"), judgeCleanTest("stale"))
		config := declared(t, "judge09", declaration(judgeProject("judge09", "//group/...", goTools, strictFindingsGate)))

		before, beforeRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		assert.Equal(t, 1, beforeRun.ExitCode, "stdout: %s\nstderr: %s", beforeRun.Stdout, beforeRun.Stderr)
		assert.Equal(t, []string{"group/stale/stale.go:8"}, judgeOnly(t, before).findingLocations())

		require.NoError(t, os.RemoveAll(filepath.Join(workspace, "group", "stale")))
		after, afterRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, afterRun.ExitCode, "stdout: %s\nstderr: %s", afterRun.Stdout, afterRun.Stderr)
		project := judgeOnly(t, after)
		assert.Equal(t, "pass", project.Verdict)
		assert.Empty(t, project.Findings)
		require.NotNil(t, project.FindingsCount)
		assert.Equal(t, 0, *project.FindingsCount)
	})

	t.Run("judge-10 and judge-29 coverage that was not measured is not a percentage and writes no lcov file", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "untested", judgeCleanSource("untested"), "")
		measured := declared(t, "judge10-measured", declaration(judgeProject("measured", "//clean/...", goTools, strictFindingsGate)))
		unmeasured := declared(t, "judge10-unmeasured", declaration(judgeProject("unmeasured", "//untested/...", goTools, strictFindingsGate)))
		folder := t.TempDir()

		control, controlRun := judgeAnswer(t, workspace, measured, "--no-baseline-update", "--output-lcov="+filepath.Join(folder, "measured.lcov"))
		require.Equal(t, 0, controlRun.ExitCode, controlRun.Stderr)
		require.NotNil(t, judgeOnly(t, control).CoveragePercent)
		assert.Equal(t, 100.0, *judgeOnly(t, control).CoveragePercent)
		assert.Contains(t, string(mustRead(t, filepath.Join(folder, "measured.lcov"))), "SF:clean/clean.go")

		asText := judgeWith(t, workspace, unmeasured, "--no-baseline-update", "--output-lcov="+filepath.Join(folder, "none.lcov"))
		asJSON, jsonRun := judgeAnswer(t, workspace, unmeasured, "--no-baseline-update")

		assert.Contains(t, asText.Stdout, "coverage not measured")
		assert.NotRegexp(t, judgeCoverageFigure, asText.Stdout)
		assert.Equal(t, 0, jsonRun.ExitCode, "stdout: %s\nstderr: %s", jsonRun.Stdout, jsonRun.Stderr)
		assert.Nil(t, judgeOnly(t, asJSON).CoveragePercent)
		assert.NotContains(t, jsonRun.Stdout, "coverage_percent")
		_, statErr := os.Stat(filepath.Join(folder, "none.lcov"))
		assert.ErrorIs(t, statErr, os.ErrNotExist)
	})

	t.Run("judge-11 and judge-12 a run cut by --timeout gives no verdict and the earlier verdict can no longer be published", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge11", declaration(judgeProject("judge11", "//clean/...", goTools, strictFindingsGate)))
		passed := judgeWith(t, workspace, config)
		require.Equal(t, 0, passed.ExitCode, "stdout: %s\nstderr: %s", passed.Stdout, passed.Stderr)
		require.Equal(t, "pass", judgeVerdictFile(t, workspace, "judge11").Verdict)
		earlier := startFakeGitHub(t)
		published := runGavelWithEnvironment(t, workspace, reportEnvironment(earlier), "report", "--github-token=secret", "--repo=octo/repo", "--commit=c1")
		conclusion, _ := earlier.conclusionOfTheLastCheck(t)
		require.Equal(t, "success", conclusion, "stdout: %s\nstderr: %s", published.Stdout, published.Stderr)

		cut := judgeWith(t, workspace, config, "--commit=c2", "--timeout=1ms")
		cutAsJSON := judgeWith(t, workspace, config, "--commit=c2", "--timeout=1ms", "--json")

		for name, result := range map[string]gavelResult{"text": cut, "json": cutAsJSON} {
			assert.Equal(t, 1, result.ExitCode, "%s\nstdout: %s\nstderr: %s", name, result.Stdout, result.Stderr)
			assert.Contains(t, result.Stderr, "the time allowed for the run (--timeout) ran out", name)
			assert.NotContains(t, result.Stdout, "VERDICT", name)
			assert.NotContains(t, result.Stdout, `"verdict"`, name)
		}
		_, statErr := os.Stat(filepath.Join(workspace, ".gavel", "results", "judge11", "verdict.json"))
		assert.ErrorIs(t, statErr, os.ErrNotExist)
		later := startFakeGitHub(t)
		reported := runGavelWithEnvironment(t, workspace, reportEnvironment(later), "report", "--github-token=secret", "--repo=octo/repo", "--commit=c1")
		assert.Contains(t, reported.Stdout+reported.Stderr, "did not finish")
		assert.Empty(t, later.requests, "nothing was sent to GitHub")
	})

	t.Run("judge-13 when git or gavel.yaml cannot be read the run stops before it writes anything", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge13", declaration(judgeProject("judge13", "//clean/...", goTools, strictFindingsGate)))
		broken := declared(t, "judge13-broken", "name: example-go-repo\nprojects: [\n")
		gavelBefore := judgeTreeOf(t, filepath.Join(workspace, ".gavel"))

		withoutGit := runGavelWithoutTheEnvironmentOfCI(t, workspace, "judge", "--config="+config)
		unreadable := runGavelWithoutTheEnvironmentOfCI(t, workspace, "judge", "--config="+broken, "--commit=c1", "--branch=main")
		missing := runGavelWithoutTheEnvironmentOfCI(t, workspace, "judge", "--config="+config+".missing", "--commit=c1", "--branch=main")

		assert.Equal(t, 1, withoutGit.ExitCode, "stdout: %s\nstderr: %s", withoutGit.Stdout, withoutGit.Stderr)
		assert.Contains(t, withoutGit.Stdout+withoutGit.Stderr, "is not a git repository, so the commit and the branch cannot be known: pass --commit to say which commit this is")
		assert.Equal(t, 1, unreadable.ExitCode, "stdout: %s\nstderr: %s", unreadable.Stdout, unreadable.Stderr)
		assert.Contains(t, unreadable.Stdout+unreadable.Stderr, "parse gavel config")
		assert.Equal(t, 1, missing.ExitCode, "stdout: %s\nstderr: %s", missing.Stdout, missing.Stderr)
		assert.Contains(t, missing.Stdout+missing.Stderr, "read gavel config")
		for name, result := range map[string]gavelResult{"without git": withoutGit, "unreadable": unreadable, "missing": missing} {
			assert.NotContains(t, result.Stdout, "VERDICT", name)
		}
		judgeNothingIn(t, workspace, "baseline", "results")
		assert.Equal(t, withoutResults(gavelBefore), withoutResults(judgeTreeOf(t, filepath.Join(workspace, ".gavel"))))

		control := runGavelWithoutTheEnvironmentOfCI(t, workspace, "judge", "--config="+config, "--commit=c1", "--branch=main")
		assert.Equal(t, 0, control.ExitCode, "stdout: %s\nstderr: %s", control.Stdout, control.Stderr)
		assert.Equal(t, "pass", judgeVerdictFile(t, workspace, "judge13").Verdict, "the same run with a commit writes its verdict")
	})

	t.Run("judge-14 an option given empty is refused and no project is judged", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge14", declaration(judgeProject("judge14", "//clean/...", goTools, strictFindingsGate)))
		base := map[string]string{"project": "--project=judge14", "branch": "--branch=main", "commit": "--commit=c1", "config": "--config=" + config, "output-sarif": "--output-sarif=" + filepath.Join(t.TempDir(), "r.sarif")}
		messages := map[string]string{
			"project": givenEmpty("project"), "branch": givenEmpty("branch"), "commit": givenEmpty("commit"),
			"config": givenEmpty("config"), "output-sarif": givenEmpty("output-sarif"),
		}

		for flag := range base {
			args := []string{"judge"}
			for other, value := range base {
				if other == flag {
					value = "--" + flag + "="
				}
				args = append(args, value)
			}
			result := runGavelWithoutTheEnvironmentOfCI(t, workspace, args...)

			assert.Equal(t, 1, result.ExitCode, "--%s\nstdout: %s\nstderr: %s", flag, result.Stdout, result.Stderr)
			assert.Contains(t, result.Stdout+result.Stderr, messages[flag], flag)
			assert.NotContains(t, result.Stdout, "VERDICT", flag)
			assert.NotContains(t, result.Stdout, "▸", flag)
			judgeNothingIn(t, workspace, "baseline", "results")
		}

		args := []string{"judge"}
		for _, value := range base {
			args = append(args, value)
		}
		control := runGavelWithoutTheEnvironmentOfCI(t, workspace, args...)
		assert.Equal(t, 0, control.ExitCode, "with every option given a value the project is judged\nstdout: %s\nstderr: %s", control.Stdout, control.Stderr)
		assert.Contains(t, control.Stdout, "▸ judge14")
	})

	t.Run("judge-15 a project that gavel.yaml does not have is an error", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge15", declaration(
			judgeProject("payments", "//clean/...", goTools, strictFindingsGate),
			judgeProject("billing", "//clean:all", goTools, strictFindingsGate),
		))

		wrong := judgeWith(t, workspace, config, "--project=paymets")

		assert.Equal(t, 1, wrong.ExitCode, "stdout: %s\nstderr: %s", wrong.Stdout, wrong.Stderr)
		assert.Contains(t, wrong.Stdout+wrong.Stderr, `project "paymets" is not declared; the declared projects are: payments, billing`)
		assert.NotContains(t, wrong.Stdout, "▸")
		assert.NotContains(t, wrong.Stdout, "VERDICT")
		judgeNothingIn(t, workspace, "baseline", "results")

		right := judgeWith(t, workspace, config, "--project=payments", "--no-baseline-update")
		assert.Equal(t, 0, right.ExitCode, "stdout: %s\nstderr: %s", right.Stdout, right.Stderr)
		assert.Contains(t, right.Stdout, "▸ payments")
	})

	t.Run("judge-16 --dry-run leaves the files of .gavel as they were", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict, accepted := acceptedErrorScene(t, workspace, "judge16")
		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
		before := judgeTreeOf(t, filepath.Join(workspace, ".gavel"))

		dry, dryRun := judgeAnswer(t, workspace, strict, "--dry-run")

		assert.Equal(t, 0, dryRun.ExitCode, "stdout: %s\nstderr: %s", dryRun.Stdout, dryRun.Stderr)
		require.NotNil(t, judgeOnly(t, dry).Delta)
		require.NotNil(t, judgeOnly(t, dry).Delta.FixedCount)
		assert.Equal(t, 1, *judgeOnly(t, dry).Delta.FixedCount, "the fix was seen")
		assert.Equal(t, before, judgeTreeOf(t, filepath.Join(workspace, ".gavel")))
		assert.Equal(t, accepted, baselineFilesOf(t, workspace, "judge16"))

		real := judgeWith(t, workspace, strict)
		assert.Equal(t, 0, real.ExitCode, "stdout: %s\nstderr: %s", real.Stdout, real.Stderr)
		assert.NotEqual(t, accepted, baselineFilesOf(t, workspace, "judge16"), "without --dry-run the same run writes the baseline")
	})

	t.Run("judge-17 with --absolute the rules also count the findings that were already accepted", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict, _ := acceptedErrorScene(t, workspace, "judge17")

		relative, relativeRun := judgeAnswer(t, workspace, strict, "--no-baseline-update")
		absolute, absoluteRun := judgeAnswer(t, workspace, strict, "--no-baseline-update", "--absolute")

		assert.Equal(t, 0, relativeRun.ExitCode, "stdout: %s\nstderr: %s", relativeRun.Stdout, relativeRun.Stderr)
		assert.Equal(t, "pass", judgeOnly(t, relative).Verdict)
		require.NotNil(t, judgeOnly(t, relative).Delta)
		assert.Equal(t, 1, judgeOnly(t, relative).Delta.ExistingCount, "the error is accepted, not new")
		assert.Equal(t, 1, absoluteRun.ExitCode, "stdout: %s\nstderr: %s", absoluteRun.Stdout, absoluteRun.Stderr)
		assert.Equal(t, "fail", judgeOnly(t, absolute).Verdict)
		assert.Equal(t, "1 error (max 0)", judgeOnly(t, absolute).ruling("code_quality").Detail)
	})

	t.Run("judge-19 without a server nothing leaves the machine", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge19", declaration(judgeProject("judge19", "//clean/...", goTools, strictFindingsGate)))
		spy := startJudgeSpy(t)
		args := []string{"judge", "--config=" + config, "--commit=c1", "--branch=main", "--no-baseline-update", "--json"}

		direct := runGavelWithEnvironment(t, workspace, nil, args...)
		require.Equal(t, 0, direct.ExitCode, "stdout: %s\nstderr: %s", direct.Stdout, direct.Stderr)
		require.Empty(t, spy.requests())

		asked := runGavelWithEnvironment(t, workspace, spy.environment(), append(args, "--server=http://gavel-server.example.test", "--token=t")...)
		require.Equal(t, 1, asked.ExitCode, "stdout: %s\nstderr: %s", asked.Stdout, asked.Stderr)
		require.NotEmpty(t, spy.requests(), "a run with a server does send requests, and the spy sees them")
		seenWithServer := len(spy.requests())

		local := runGavelWithEnvironment(t, workspace, spy.environment(), args...)

		assert.Equal(t, 0, local.ExitCode, "stdout: %s\nstderr: %s", local.Stdout, local.Stderr)
		assert.Equal(t, "pass", judgeOnly(t, judgePromiseDecoded(t, local)).Verdict)
		assert.Equal(t, judgeOnly(t, judgePromiseDecoded(t, direct)).Verdict, judgeOnly(t, judgePromiseDecoded(t, local)).Verdict)
		assert.Len(t, spy.requests(), seenWithServer, "the run without a server sent nothing")
	})

	t.Run("judge-23 --no-baseline-update still writes the verdict file", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict, accepted := acceptedErrorScene(t, workspace, "judge23")
		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
		require.NoError(t, os.RemoveAll(filepath.Join(workspace, ".gavel", "results")))

		kept := judgeWith(t, workspace, strict, "--no-baseline-update")

		assert.Equal(t, 0, kept.ExitCode, "stdout: %s\nstderr: %s", kept.Stdout, kept.Stderr)
		saved := judgeVerdictFile(t, workspace, "judge23")
		assert.Equal(t, "pass", saved.Verdict)
		assert.Equal(t, "c1", saved.CommitSHA)
		assert.Equal(t, accepted, baselineFilesOf(t, workspace, "judge23"))

		written := judgeWith(t, workspace, strict)
		assert.Equal(t, 0, written.ExitCode, "stdout: %s\nstderr: %s", written.Stdout, written.Stderr)
		assert.NotEqual(t, accepted, baselineFilesOf(t, workspace, "judge23"), "the same run without the flag writes the baseline")
	})

	t.Run("judge-25 the file given in --config is used instead of the declaration of the workspace", func(t *testing.T) {
		workspace := usableWorkspace(t)
		other := declared(t, "judge25", declaration(judgeProject("from-the-other-file", "//clean/...", goTools, strictFindingsGate)))
		defaultFile := string(mustRead(t, filepath.Join(workspace, ".gavel", "gavel.yaml")))
		require.Contains(t, defaultFile, "- name: api-gateway")
		require.NotContains(t, defaultFile, "from-the-other-file")

		answer, run := judgeAnswer(t, workspace, other, "--no-baseline-update")

		assert.Equal(t, 0, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		assert.Equal(t, []string{"from-the-other-file"}, answer.names())
	})

	t.Run("judge-28 a checkout with no branch warns, in the text, the JSON and the verdict file, and the branch is absent", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeRepository(t, workspace)
		judgeGit(t, workspace, "checkout", "-q", "--detach")
		config := declared(t, "judge28", declaration(judgeProject("judge28", "//clean/...", goTools, strictFindingsGate)))
		detached := func(flags ...string) (judgePromiseProject, gavelResult) {
			t.Helper()
			run := runGavelInDir(t, workspace, append([]string{"judge", "--config=" + config, "--json", "--no-baseline-update"}, flags...)...)
			return judgeOnly(t, judgePromiseDecoded(t, run)), run
		}

		project, run := detached()
		assert.Equal(t, 0, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		assert.Contains(t, run.Stderr, "no branch")
		assert.Contains(t, run.Stderr, "--branch")
		assert.Empty(t, project.Branch, "git gave no branch, so there is none to invent")
		note, noted := project.noteWith("no_branch")
		require.True(t, noted, "notes: %+v", project.Notes)
		assert.Equal(t, "The checkout has no branch, so the result does not say which branch it is of: pass --branch.", note.Text)
		assert.NotContains(t, note.Text, "baseline of a branch")
		assert.Contains(t, run.Stderr, "warning: the checkout has no branch, so the result does not say which branch it is of; pass --branch")
		assert.NotContains(t, run.Stderr, "baseline of a branch")
		saved := judgeVerdictFile(t, workspace, "judge28")
		assert.Empty(t, saved.Branch)
		_, savedNote := saved.noteWith("no_branch")
		assert.True(t, savedNote, "the verdict file keeps the note: %+v", saved.Notes)

		beforeWriting := baselineFilesOf(t, workspace, "judge28")
		written := runGavelInDir(t, workspace, "judge", "--config="+config, "--json")
		require.Equal(t, 0, written.ExitCode, "stdout: %s\nstderr: %s", written.Stdout, written.Stderr)
		t.Logf("a passing run of the detached checkout changed the baseline: %v", !assert.ObjectsAreEqual(beforeWriting, baselineFilesOf(t, workspace, "judge28")))
		text := runGavelInDir(t, workspace, "judge", "--config="+config, "--no-baseline-update")
		assert.Contains(t, text.Stderr+text.Stdout, "no branch")

		given, givenRun := detached("--branch=main")
		assert.Equal(t, 0, givenRun.ExitCode, "stdout: %s\nstderr: %s", givenRun.Stdout, givenRun.Stderr)
		assert.NotContains(t, givenRun.Stderr, "no branch")
		assert.Equal(t, "main", given.Branch)
		_, stillNoted := given.noteWith("no_branch")
		assert.False(t, stillNoted, "with --branch the note is gone")

		judgeGit(t, workspace, "checkout", "-q", "main")
		onBranch, onBranchRun := detached()
		assert.Equal(t, 0, onBranchRun.ExitCode, "stdout: %s\nstderr: %s", onBranchRun.Stdout, onBranchRun.Stderr)
		assert.NotContains(t, onBranchRun.Stderr, "no branch")
		assert.Equal(t, "main", onBranch.Branch)
	})

	t.Run("judge-27 and judge-30 the SARIF file holds the findings of the JSON, and --summary lists none", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "judge27", declaration(judgeProject("judge27", "//clean/...", goTools, strictFindingsGate)))
		changedFile(t, workspace, "clean/clean.go", judgeThreeErrorsSource())
		output := filepath.Join(t.TempDir(), "r.sarif")

		answer, run := judgeAnswer(t, workspace, config, "--no-baseline-update", "--output-sarif="+output)
		listed := judgeWith(t, workspace, config, "--no-baseline-update")
		summary := judgeWith(t, workspace, config, "--no-baseline-update", "--summary")

		assert.Equal(t, 1, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		fromJSON := judgeOnly(t, answer).findingLocations()
		require.Len(t, fromJSON, 3)
		assert.ElementsMatch(t, []string{"clean/clean.go:8", "clean/clean.go:9", "clean/clean.go:10"}, fromJSON)
		assert.ElementsMatch(t, fromJSON, judgeSarifOf(t, output).locations())

		assert.Contains(t, listed.Stdout, "clean/clean.go", "the findings are listed without --summary")
		assert.Equal(t, 1, summary.ExitCode)
		assert.Contains(t, summary.Stdout, "VERDICT: FAIL")
		assert.Contains(t, summary.Stdout, "3 new")
		assert.Contains(t, summary.Stdout, "code_quality: FAIL")
		assert.NotContains(t, summary.Stdout, "clean/clean.go")
		assert.NotContains(t, summary.Stdout, "errcheck")
	})
}

func runNames(document judgePromiseSarif) []string {
	var names []string
	for _, run := range document.Runs {
		names = append(names, run.Tool.Driver.Name)
	}
	return names
}

const judge31DegradedNotification = `\"executionSuccessful\":true,\"toolExecutionNotifications\":[{\"level\":\"warning\",\"message\":{\"text\":\"mark could not read a file\"}}]`

type judge31Scene struct {
	name      string
	workspace string
	tool      string
	declare   func(t *testing.T, project string, gated bool) (complete, partial string)
	spoil     func(t *testing.T)
	mend      func(t *testing.T)
}

func judge31Run(t *testing.T, workspace, command, config string, flags ...string) gavelResult {
	t.Helper()
	args := append([]string{command, "--config=" + config, "--commit=c1", "--branch=main"}, flags...)
	return runGavelInDir(t, workspace, args...)
}

func judge31Answer(t *testing.T, workspace, command, config string, flags ...string) (judgePromiseProject, gavelResult) {
	t.Helper()
	result := judge31Run(t, workspace, command, config, append(flags, "--json")...)
	return judgeOnly(t, judgePromiseDecoded(t, result)), result
}

func (scene judge31Scene) keepsTheBaselineAndFails(t *testing.T) {
	for _, gated := range []bool{true, false} {
		for _, command := range []string{"judge", "lint"} {
			gate := "gate"
			if !gated {
				gate = "nogate"
			}
			t.Run(fmt.Sprintf("judge-31 %s %s %s", scene.name, command, gate), func(t *testing.T) {
				project := fmt.Sprintf("j31%s%s%s", scene.name, command, gate)
				complete, partial := scene.declare(t, project, gated)
				workspace := scene.workspace

				seeding, seedingRun := judge31Answer(t, workspace, command, complete)
				require.Equal(t, 0, seedingRun.ExitCode, "stdout: %s\nstderr: %s", seedingRun.Stdout, seedingRun.Stderr)
				require.Equal(t, "pass", seeding.Verdict)
				accepted := baselineFilesOf(t, workspace, project)

				scene.spoil(t)
				answer, run := judge31Answer(t, workspace, command, partial)
				asText := judge31Run(t, workspace, command, partial)

				assert.Equal(t, 1, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
				assert.Equal(t, "fail", answer.Verdict)
				assert.True(t, answer.AnalysisIncomplete)
				assert.Equal(t, "failed", answer.ruling("tool_execution").State)
				assert.Contains(t, answer.ruling("tool_execution").Detail, scene.tool)
				assert.Equal(t, 1, asText.ExitCode, "stdout: %s\nstderr: %s", asText.Stdout, asText.Stderr)
				assert.Contains(t, asText.Stdout, "VERDICT: FAIL")
				assert.NotContains(t, asText.Stdout, "VERDICT: PASS")
				assert.Contains(t, asText.Stdout, scene.tool)
				assert.Equal(t, accepted, baselineFilesOf(t, workspace, project), "what the baseline accepted is as it was, byte for byte")

				writtenBaseline(t, workspace, project, nil)
				first, firstRun := judge31Answer(t, workspace, command, partial)
				assert.Equal(t, 1, firstRun.ExitCode, "stdout: %s\nstderr: %s", firstRun.Stdout, firstRun.Stderr)
				assert.Equal(t, "fail", first.Verdict)
				assert.Empty(t, baselineFilesOf(t, workspace, project), "a first run that did not complete creates no baseline")
				judgeNothingIn(t, workspace, filepath.Join("baseline", project))

				scene.mend(t)
				control, controlRun := judge31Answer(t, workspace, command, complete)
				assert.Equal(t, 0, controlRun.ExitCode, "the same project, complete, passes: %s", controlRun.Stdout)
				assert.Equal(t, "pass", control.Verdict)
				assert.False(t, control.AnalysisIncomplete)
				assert.Equal(t, "passed", control.ruling("tool_execution").State)
				if gated {
					assert.NotEmpty(t, baselineFilesOf(t, workspace, project), "the complete run does create the first baseline")
				}
			})
		}
	}
}

func TestJudgePromisesOnAnAnalysisThatDidNotComplete(t *testing.T) {
	t.Run("judge-31 a tool that analysed nothing in the project", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeTouchedConfigs(t, workspace)
		initialised := runGavelInDir(t, workspace, "init", "--from="+declared(t, "judge31-init", declaration(judgeProject("judge31", "//clean/...", goTools+"\n        python: [ruff]", openFindingsGate))))
		require.Equal(t, 0, initialised.ExitCode, "stdout: %s\nstderr: %s", initialised.Stdout, initialised.Stderr)

		judge31Scene{
			name:      "nothing",
			workspace: workspace,
			tool:      "ruff",
			declare: func(t *testing.T, project string, gated bool) (string, string) {
				gate := ""
				if gated {
					gate = openFindingsGate
				}
				return declared(t, project+"-complete", declaration(judgeProject(project, "//clean/...", goTools, gate))),
					declared(t, project+"-partial", declaration(judgeProject(project, "//clean/...", goTools+"\n        python: [ruff]", gate)))
			},
			spoil: func(t *testing.T) { changedFile(t, workspace, "clean/clean.go", sourceWithOneError) },
			mend:  func(t *testing.T) { changedFile(t, workspace, "clean/clean.go", cleanPackageSource) },
		}.keepsTheBaselineAndFails(t)
	})

	t.Run("judge-31 the reason of a tool that analysed nothing says what to do", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeTouchedConfigs(t, workspace)
		config := declared(t, "judge31-reason", declaration(judgeProject("judge31reason", "//clean/...", goTools+"\n        python: [ruff]", openFindingsGate)))
		initialised := runGavelInDir(t, workspace, "init", "--from="+config)
		require.Equal(t, 0, initialised.ExitCode, "stdout: %s\nstderr: %s", initialised.Stdout, initialised.Stderr)

		answer, run := judge31Answer(t, workspace, "judge", config, "--no-baseline-update")

		assert.Equal(t, 1, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		assert.Equal(t, "ruff: analysed nothing in this project: take it out of tooling, or correct the pattern of the project", answer.ruling("tool_execution").Detail)
	})

	t.Run("judge-31 a run over one file does not fail for the tools of other languages", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeTouchedConfigs(t, workspace)
		config := declared(t, "judge31-file", declaration(judgeProject("judge31file", "//clean/...", goTools+"\n        python: [ruff]", openFindingsGate)))
		initialised := runGavelInDir(t, workspace, "init", "--from="+config)
		require.Equal(t, 0, initialised.ExitCode, "stdout: %s\nstderr: %s", initialised.Stdout, initialised.Stderr)

		answer, run := judge31Answer(t, workspace, "lint", config, "--no-baseline-update", "--target-file=clean/clean.go")

		assert.Equal(t, 0, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		assert.Equal(t, "pass", answer.Verdict)
		assert.Equal(t, "passed", answer.ruling("tool_execution").State)
	})

	t.Run("judge-31 a bridge that analysed only part of the project", func(t *testing.T) {
		workspace := usableWorkspace(t)
		gateBridgeScene(t, workspace)
		changedFile(t, workspace, "clean/clean.go", gateMarkedSource("warning w1"))
		judge31Scene{
			name:      "bridge",
			workspace: workspace,
			tool:      "mark",
			declare: func(t *testing.T, project string, gated bool) (string, string) {
				gate := ""
				if gated {
					gate = openFindingsGate
				}
				config := declared(t, project, declaration(judgeProject(project, "//clean/...", goTools, gate, gateBridgeLines...)))
				return config, config
			},
			spoil: func(t *testing.T) {
				changedFile(t, workspace, "tools/lint/mark.sh", strings.Replace(gateBridgeScript, `\"executionSuccessful\":true`, judge31DegradedNotification, 1))
				changedFile(t, workspace, "clean/clean.go", gateMarkedSource("warning w1", "warning w2"))
			},
			mend: func(t *testing.T) {
				changedFile(t, workspace, "tools/lint/mark.sh", gateBridgeScript)
				changedFile(t, workspace, "clean/clean.go", gateMarkedSource("warning w1"))
			},
		}.keepsTheBaselineAndFails(t)
	})
}

func TestJudgePromisesOnAFileThatAToolCannotRead(t *testing.T) {
	workspace := pythonWorkspaceOf(t)
	write := func(t *testing.T, relative, content string) {
		t.Helper()
		path := filepath.Join(workspace, relative)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	t.Run("judge-05 when a tool analysed only part of the project the answer says that the analysis is incomplete", func(t *testing.T) {
		dir := filepath.Join(workspace, ".gavel-e2e-configs")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		config := filepath.Join(dir, "judge05.yaml")
		require.NoError(t, os.WriteFile(config, []byte(declaration("    - name: judge05\n"+pythonRuffGate)), 0o644))
		judged := func(t *testing.T) (judgePromiseProject, gavelResult) {
			t.Helper()
			text := judge31Run(t, workspace, "judge", config, "--no-baseline-update")
			answer, _ := judge31Answer(t, workspace, "judge", config, "--no-baseline-update")
			return answer, text
		}
		unread := map[string]string{
			"in another encoding, which Python accepts": "# -*- coding: latin-1 -*-\n\"\"\"Module b.\"\"\"\n\nNAME = \"caf\xe9\"\n",
			"with a syntax error":                       pythonSyntaxError,
		}

		whole, wholeText := judged(t)
		assert.False(t, whole.AnalysisIncomplete)
		assert.Equal(t, "pass", whole.Verdict)
		assert.Equal(t, 0, wholeText.ExitCode, "stdout: %s\nstderr: %s", wholeText.Stdout, wholeText.Stderr)
		assert.Contains(t, wholeText.Stdout, "PASS")
		assert.NotContains(t, wholeText.Stdout, "incomplete")

		for name, content := range unread {
			t.Run("judge-05 a file "+name, func(t *testing.T) {
				write(t, "extra/b.py", content)
				t.Cleanup(func() { write(t, "extra/b.py", pythonSecondFile) })

				partial, partialText := judged(t)

				assert.True(t, partial.AnalysisIncomplete)
				assert.Equal(t, "fail", partial.Verdict)
				assert.Contains(t, partial.ruling("tool_execution").Detail, "extra/b.py")
				assert.Equal(t, 1, partialText.ExitCode)
				assert.Contains(t, partialText.Stdout, "incomplete")
				assert.Contains(t, partialText.Stdout, "extra/b.py")
			})
		}
	})

	t.Run("judge-31 a tool that could not read a file of the project", func(t *testing.T) {
		judge31Scene{
			name:      "python",
			workspace: workspace,
			tool:      "ruff",
			declare: func(t *testing.T, project string, gated bool) (string, string) {
				body := "    - name: " + project + "\n" + strings.Replace(pythonRuffGate, "      quality_gate:\n        findings:\n            max_error: 100000\n            max_warning: 100000\n", "", 1)
				if gated {
					body = "    - name: " + project + "\n" + pythonRuffGate
				}
				dir := filepath.Join(workspace, ".gavel-e2e-configs")
				require.NoError(t, os.MkdirAll(dir, 0o755))
				config := filepath.Join(dir, project+".yaml")
				require.NoError(t, os.WriteFile(config, []byte(declaration(body)), 0o644))
				return config, config
			},
			spoil: func(t *testing.T) { write(t, "extra/b.py", pythonSyntaxError) },
			mend:  func(t *testing.T) { write(t, "extra/b.py", pythonSecondFile) },
		}.keepsTheBaselineAndFails(t)
	})
}
