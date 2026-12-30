//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

const (
	goTools = "go: [golangci-lint, archtest]"

	openFindingsGate = `        findings:
            max_error: 100000
            max_warning: 100000
`
	strictFindingsGate = `        findings:
            max_error: 0
            max_warning: 100000
`

	sourceWithOneError = `// Package clean has one unchecked error.
package clean

import "os"

// Add removes a file and returns the sum of a and b.
func Add(a, b int) int {
	os.Remove("x")
	return a + b
}
`

	sourceThatDoesNotCompile = "package clean\n\nfunc broken( {\n"
)

type lintPromiseRuling struct {
	Subtype   string `json:"subtype"`
	State     string `json:"state"`
	Detail    string `json:"detail"`
	Evaluated bool   `json:"evaluated"`
}

type lintPromiseFinding struct {
	Severity string `json:"severity"`
	Status   string `json:"status"`
	FilePath string `json:"file_path"`
	Line     int    `json:"line"`
}

type lintPromiseDelta struct {
	NewCount      int  `json:"new_count"`
	FixedCount    *int `json:"fixed_count"`
	ExistingCount int  `json:"existing_count"`
}

type lintPromiseProject struct {
	Name               string               `json:"name"`
	Verdict            string               `json:"verdict"`
	GateFrom           string               `json:"gate_from"`
	JudgedBy           string               `json:"judged_by"`
	AnalysisIncomplete bool                 `json:"analysis_incomplete"`
	CoveragePercent    *float64             `json:"coverage_percent"`
	FindingsCount      *int                 `json:"findings_count"`
	Rulings            []lintPromiseRuling  `json:"rulings"`
	Findings           []lintPromiseFinding `json:"findings"`
	Delta              *lintPromiseDelta    `json:"delta"`
	UnanalyzedTools    []string             `json:"unanalyzed_tools"`
}

func (project lintPromiseProject) ruling(subtype string) lintPromiseRuling {
	for _, ruling := range project.Rulings {
		if ruling.Subtype == subtype {
			return ruling
		}
	}
	return lintPromiseRuling{}
}

func (project lintPromiseProject) countOf(severity string) int {
	count := 0
	for _, finding := range project.Findings {
		if finding.Severity == severity {
			count++
		}
	}
	return count
}

type lintPromiseAnswer struct {
	Projects []lintPromiseProject `json:"projects"`
	Skipped  []json.RawMessage    `json:"skipped"`
}

func gatedProject(name, pattern, tooling, gate string) string {
	return fmt.Sprintf(`    - name: %s
      pattern: %s
      tooling:
        %s
      quality_gate:
%s`, name, pattern, tooling, gate)
}

func lintWith(t *testing.T, workspace, config string, flags ...string) gavelResult {
	t.Helper()
	args := append([]string{"lint", "--config=" + config, "--commit=c1", "--branch=main"}, flags...)
	return runGavelInDir(t, workspace, args...)
}

func lintAnswer(t *testing.T, workspace, config string, flags ...string) (lintPromiseAnswer, gavelResult) {
	t.Helper()
	result := lintWith(t, workspace, config, append(flags, "--json")...)
	var answer lintPromiseAnswer
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &answer), "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	return answer, result
}

func onlyProject(t *testing.T, answer lintPromiseAnswer) lintPromiseProject {
	t.Helper()
	require.Len(t, answer.Projects, 1)
	return answer.Projects[0]
}

func baselineFilesOf(t *testing.T, workspace, project string) map[string]string {
	t.Helper()
	root := filepath.Join(workspace, ".gavel", "baseline", project)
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

func fingerprintsIn(findings string) []string {
	var found []string
	for _, line := range strings.Split(findings, "\n") {
		if fields := strings.Split(line, "\t"); fields[0] != "" {
			found = append(found, fields[0])
		}
	}
	return found
}

func acceptedErrorScene(t *testing.T, workspace, project string) (strict string, accepted map[string]string) {
	t.Helper()
	changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
	open := declared(t, project+"-open", declaration(gatedProject(project, "//clean/...", goTools, openFindingsGate)))
	strict = declared(t, project+"-strict", declaration(gatedProject(project, "//clean/...", goTools, strictFindingsGate)))

	seeding := lintWith(t, workspace, open)
	require.Equal(t, 0, seeding.ExitCode, "stdout: %s\nstderr: %s", seeding.Stdout, seeding.Stderr)
	accepted = baselineFilesOf(t, workspace, project)
	require.Len(t, fingerprintsIn(accepted["findings"]), 1, "the baseline accepted the one error of the file: %v", accepted)
	return strict, accepted
}

func createdFile(t *testing.T, workspace, relative, content string) {
	t.Helper()
	path := filepath.Join(workspace, relative)
	topmost := path
	for directory := filepath.Dir(path); directory != workspace; directory = filepath.Dir(directory) {
		if _, err := os.Stat(directory); err != nil {
			topmost = directory
		}
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(topmost)) })
}

func writtenBaseline(t *testing.T, workspace, project string, files map[string]string) {
	t.Helper()
	root := filepath.Join(workspace, ".gavel", "baseline", project)
	require.NoError(t, os.RemoveAll(root))
	for relative, content := range files {
		path := filepath.Join(root, relative)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
}

const (
	serverAdminEmail       = "admin@gavel.local"
	serverAdminFirst       = "changeme"
	serverAdminPassword    = "lint-promises-password-123!"
	serverStartLimit       = 60 * time.Second
	serverPollEvery        = 200 * time.Millisecond
	serverRequestLimit     = 30 * time.Second
	serverGateRefusingErrs = `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":0,"max_warning":1000000,"max_note":1000000}}}]}`
)

type lintPromiseServer struct {
	url     string
	session *http.Cookie
	token   string
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())
	return address
}

func serverBinaryPath(t *testing.T) string {
	t.Helper()
	if binary := os.Getenv("GAVEL_SERVER_BINARY"); binary != "" {
		if _, err := os.Stat(binary); err == nil {
			return binary
		}
		t.Skipf("GAVEL_SERVER_BINARY set to %s but file not found", binary)
	}
	root := projectRoot(t)
	output, err := exec.Command("bazel", "cquery", "//apps/server/cmd/gavel-server", "--output=files").Output()
	if err == nil {
		binary := filepath.Join(root, strings.TrimSpace(string(output)))
		if _, err := os.Stat(binary); err == nil {
			return binary
		}
	}
	t.Skip("gavel-server binary not found, run: bazel build //apps/server/cmd/gavel-server")
	return ""
}

func databaseOfItsOwn(t *testing.T, purpose string) string {
	t.Helper()
	ctx := context.Background()
	sharedDSN := testkit.TestDSN(t)
	admin, err := database.Open(ctx, sharedDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	name := testkit.OwnDatabaseName(purpose)
	_, err = admin.DB.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := admin.DB.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		require.NoError(t, dropErr)
	})
	dsn := strings.Replace(sharedDSN, "/gaveltest?", "/"+name+"?", 1)
	require.NotEqual(t, sharedDSN, dsn, "the database of the tests must be named gaveltest")
	return dsn
}

func serverCall(t *testing.T, method, url, body string, session *http.Cookie, bearer string) (int, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), serverRequestLimit)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, url, bytes.NewBufferString(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	if session != nil {
		request.AddCookie(session)
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, answer
}

func sessionOf(t *testing.T, url, password string) *http.Cookie {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url+"/api/v1/sessions", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":%q}`, serverAdminEmail, password)))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	for _, cookie := range response.Cookies() {
		if cookie.Name == "gavel_session" {
			return cookie
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func startLintServer(t *testing.T) lintPromiseServer {
	t.Helper()
	address := freeAddress(t)
	url := "http://" + address
	cmd := exec.Command(serverBinaryPath(t), "serve")
	cmd.Env = []string{
		"GAVEL_DATABASE_URL=" + databaseOfItsOwn(t, "lintpromises"),
		"GAVEL_ADDR=" + address,
		"GAVEL_SECURE_COOKIES=false",
		"GAVEL_ADMIN_PASSWORD=" + serverAdminFirst,
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + os.Getenv("PATH"),
	}
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	deadline := time.Now().Add(serverStartLimit)
	for {
		response, err := http.Get(url + "/api/v1/health")
		if err == nil {
			ready := response.StatusCode == http.StatusOK
			response.Body.Close()
			if ready {
				break
			}
		}
		require.True(t, time.Now().Before(deadline), "the server was not ready within %s", serverStartLimit)
		time.Sleep(serverPollEvery)
	}

	first := sessionOf(t, url, serverAdminFirst)
	status, body := serverCall(t, http.MethodPost, url+"/api/v1/me/password",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, serverAdminFirst, serverAdminPassword), first, "")
	require.Equal(t, http.StatusNoContent, status, string(body))
	session := sessionOf(t, url, serverAdminPassword)
	status, body = serverCall(t, http.MethodPost, url+"/api/v1/me/tokens", `{"name":"lint-promises","scopes":["ingest","project_sync"]}`, session, "")
	require.Equal(t, http.StatusCreated, status, string(body))
	var created struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(body, &created))
	require.NotEmpty(t, created.Token)
	return lintPromiseServer{url: url, session: session, token: created.Token}
}

func (server lintPromiseServer) hasProject(t *testing.T, key, gate string) {
	t.Helper()
	status, body := serverCall(t, http.MethodPost, server.url+"/api/v1/projects",
		fmt.Sprintf(`{"key":%q,"name":%q,"target_pattern":"//clean/..."}`, key, key), server.session, "")
	require.Equal(t, http.StatusCreated, status, string(body))
	status, body = serverCall(t, http.MethodPut, server.url+"/api/v1/projects/"+key+"/quality-gate", gate, server.session, "")
	require.Equal(t, http.StatusNoContent, status, string(body))
}

func (server lintPromiseServer) runsOf(t *testing.T, key string) int {
	t.Helper()
	status, body := serverCall(t, http.MethodGet, server.url+"/api/v1/projects/"+key+"/casefiles", "", server.session, "")
	require.Equal(t, http.StatusOK, status, string(body))
	var list struct {
		Items []json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &list))
	return len(list.Items)
}

func (server lintPromiseServer) flags() []string {
	return []string{"--server=" + server.url, "--token=" + server.token}
}

func TestLintPromises(t *testing.T) {
	t.Run("lint-01 a tool that fails to run fails the verdict", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint01", declaration(gatedProject("lint01", "//clean/...", goTools, openFindingsGate)))

		working, workingRun := lintAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, workingRun.ExitCode, workingRun.Stderr)
		require.Equal(t, "passed", onlyProject(t, working).ruling("tool_execution").State)

		changedFile(t, workspace, ".golangci.yml", "[[[\n")
		broken, brokenRun := lintAnswer(t, workspace, config, "--no-baseline-update")
		asText := lintWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, brokenRun.ExitCode, "stderr: %s", brokenRun.Stderr)
		project := onlyProject(t, broken)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, "failed", project.ruling("tool_execution").State)
		assert.Equal(t, 1, asText.ExitCode)
		assert.Contains(t, asText.Stdout, "VERDICT: FAIL")
		assert.Contains(t, asText.Stdout, "tool_execution: FAIL — golangci-lint: golangci-lint failed to run: exit status 3")
	})

	t.Run("lint-02 a part that does not build fails the verdict and says what was not analysed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint02", declaration(gatedProject("lint02", "//clean/...", goTools, openFindingsGate)))

		clean, cleanRun := lintAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, cleanRun.ExitCode, cleanRun.Stderr)
		require.False(t, onlyProject(t, clean).AnalysisIncomplete)

		changedFile(t, workspace, "clean/clean.go", sourceThatDoesNotCompile)
		broken, brokenRun := lintAnswer(t, workspace, config, "--no-baseline-update")
		asText := lintWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, brokenRun.ExitCode)
		project := onlyProject(t, broken)
		assert.Equal(t, "fail", project.Verdict)
		assert.True(t, project.AnalysisIncomplete)
		assert.Equal(t, 1, asText.ExitCode)
		assert.Contains(t, asText.Stdout, "VERDICT: FAIL")
		assert.Contains(t, asText.Stdout, "//clean:clean")
		assert.Contains(t, asText.Stdout, "clean/clean.go:3")
		assert.Contains(t, asText.Stdout, "what did not build was not analysed")
	})

	t.Run("lint-03 an analysis that did not complete leaves the baseline files as they were", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict, accepted := acceptedErrorScene(t, workspace, "lint03")

		changedFile(t, workspace, "clean/clean.go", sourceThatDoesNotCompile)
		broken, brokenRun := lintAnswer(t, workspace, strict)

		assert.Equal(t, 1, brokenRun.ExitCode)
		assert.True(t, onlyProject(t, broken).AnalysisIncomplete)
		assert.Equal(t, accepted, baselineFilesOf(t, workspace, "lint03"))
	})

	t.Run("lint-04 a run that passes never adds a finding to the baseline", func(t *testing.T) {
		t.Run("lint-04 with a coverage rule in the gate and without one", func(t *testing.T) {
			gates := map[string]string{
				"with":    warningsUpToFive + "        coverage:\n            min: 0\n",
				"without": warningsUpToFive,
			}
			for name, gate := range gates {
				workspace := usableWorkspace(t)
				project := "lint04-" + name
				config := baselineConfig(t, project, project, gate)
				baselineSavedBy(t, workspace, config, project, cleanPackageSource)
				before := baselineFilesOf(t, workspace, project)
				changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)

				answer, result := lintAnswer(t, workspace, config)
				asText := lintWith(t, workspace, config)
				afterLint := baselineFilesOf(t, workspace, project)
				again, _ := lintAnswer(t, workspace, config)

				assert.Equal(t, 0, result.ExitCode, "%s: %s", name, result.Stdout)
				assert.Equal(t, "pass", onlyProject(t, answer).Verdict, name)
				tests := onlyProject(t, answer).ruling("tests")
				assert.Equal(t, "not_evaluated", tests.State, name)
				assert.False(t, tests.Evaluated, name)
				assert.Contains(t, asText.Stdout, "tests: NOT EVALUATED", name)
				assert.Contains(t, asText.Stdout, "VERDICT: PASS", name)
				assert.Equal(t, before, afterLint, name)
				require.NotNil(t, onlyProject(t, again).Delta, name)
				assert.Equal(t, 2, onlyProject(t, again).Delta.NewCount, "%s: the next run still says they are new", name)

				judged, judgedRun := baselineJudgeAnswer(t, workspace, config)
				assert.Equal(t, 0, judgedRun.ExitCode, "%s: %s", name, judgedRun.Stdout)
				require.NotNil(t, judged.Delta, name)
				assert.Equal(t, 2, judged.Delta.NewCount, name)
				assert.Len(t, acceptedFindings(t, workspace, project), 2, "%s: control: a judge with the tests in green does accept them", name)
			}
		})

		t.Run("lint-04 with no quality gate", func(t *testing.T) {
			workspace := usableWorkspace(t)
			config := declared(t, "lint04-nogate", declaration(judgeProject("lint04nogate", "//clean/...", goTools, "")))
			changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
			seeding := baselineJudgeWith(t, workspace, config)
			require.Equal(t, 0, seeding.ExitCode, "stdout: %s\nstderr: %s", seeding.Stdout, seeding.Stderr)
			before := baselineFilesOf(t, workspace, "lint04nogate")
			require.Contains(t, before, "findings")
			changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)

			result := lintWith(t, workspace, config)
			again, _ := lintAnswer(t, workspace, config, "--no-baseline-update")

			assert.Equal(t, 0, result.ExitCode, result.Stdout)
			assert.Contains(t, result.Stdout, "VERDICT: PASS")
			assert.Equal(t, before, baselineFilesOf(t, workspace, "lint04nogate"))
			require.NotNil(t, onlyProject(t, again).Delta)
			assert.Equal(t, 2, onlyProject(t, again).Delta.NewCount)
		})

		t.Run("lint-04 a new architecture violation within the limit", func(t *testing.T) {
			workspace := usableWorkspace(t)
			changedFile(t, workspace, ".gavel/architecture.yml", archLayers)
			archPackage(t, workspace, "infra", "x", "")
			archPackage(t, workspace, "infra", "y", "")
			archPackage(t, workspace, "domain", "a", "x")
			archPackage(t, workspace, "domain", "b", "")
			config := declared(t, "lint04-arch", declaration(gatedProject("lint04arch", "//arch/...", goTools, violationsUpToFive)))
			seeding := baselineJudgeWith(t, workspace, config)
			require.Equal(t, 0, seeding.ExitCode, "stdout: %s\nstderr: %s", seeding.Stdout, seeding.Stderr)
			before := baselineFilesOf(t, workspace, "lint04arch")
			require.Len(t, strings.Split(strings.TrimSpace(before["architecture"]), "\n"), 1, "the baseline accepted the one violation: %v", before)
			changedFile(t, workspace, "arch/domain/b/b.go", fmt.Sprintf(archPackageImporting, "b", "y"))
			changedFile(t, workspace, "arch/domain/b/BUILD.bazel", fmt.Sprintf(archDomainBuild, "b", "domain", `"//arch/infra/y"`))

			result := lintWith(t, workspace, config)
			afterLint := baselineFilesOf(t, workspace, "lint04arch")
			judged, _ := baselineJudgeAnswer(t, workspace, config, "--no-baseline-update")

			assert.Equal(t, 0, result.ExitCode, result.Stdout)
			assert.Equal(t, before, afterLint)
			require.NotNil(t, judged.Newness)
			assert.Equal(t, 1, judged.Newness.NewViolations, "the violation is still new for a judge")
			assert.Equal(t, 1, judged.Newness.AcceptedViolations)
		})

		t.Run("lint-04 a judge that failed because of a test, a lint that passes, and a judge", func(t *testing.T) {
			workspace := usableWorkspace(t)
			config := baselineConfig(t, "lint04-sequence", "lint04seq", warningsUpToFive)
			baselineSavedBy(t, workspace, config, "lint04seq", cleanPackageSource)
			before := baselineFilesOf(t, workspace, "lint04seq")
			changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)
			changedFile(t, workspace, "clean/clean_test.go", testThatFails)

			failed, failedRun := baselineJudgeAnswer(t, workspace, config)
			afterFailed := baselineFilesOf(t, workspace, "lint04seq")
			linted := lintWith(t, workspace, config)
			afterLint := baselineFilesOf(t, workspace, "lint04seq")
			stillNew, stillNewRun := baselineJudgeAnswer(t, workspace, config)

			assert.Equal(t, 1, failedRun.ExitCode, failedRun.Stdout)
			assert.Equal(t, "fail", failed.Verdict)
			assert.Equal(t, before, afterFailed)
			assert.Equal(t, 0, linted.ExitCode, linted.Stdout)
			assert.Equal(t, before, afterLint, "the lint passed and accepted nothing of what the judge had refused")
			assert.Equal(t, 1, stillNewRun.ExitCode)
			require.NotNil(t, stillNew.Delta)
			assert.Equal(t, 2, stillNew.Delta.NewCount)
			assert.Equal(t, 2, stillNew.Newness.NewFindings)

			changedFile(t, workspace, "clean/clean_test.go", cleanPackageTest)
			control, controlRun := baselineJudgeAnswer(t, workspace, config)
			assert.Equal(t, 0, controlRun.ExitCode, controlRun.Stdout)
			assert.Equal(t, 2, control.Delta.NewCount)
			assert.Len(t, acceptedFindings(t, workspace, "lint04seq"), 2, "control: with the test in green the judge accepts the two warnings")
		})
	})

	t.Run("lint-05 the saved verdict that report publishes is never changed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint05", declaration(gatedProject("lint05", "//clean/...", goTools, strictFindingsGate)))
		judged := runGavelInDir(t, workspace, "judge", "--config="+config, "--commit=c1", "--branch=main")
		require.Equal(t, 0, judged.ExitCode, "stdout: %s\nstderr: %s", judged.Stdout, judged.Stderr)
		saved := filepath.Join(workspace, ".gavel", "results", "lint05", "verdict.json")
		before := mustRead(t, saved)
		require.Contains(t, string(before), `"pass"`)

		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
		for name, flags := range map[string][]string{
			"plain":              nil,
			"json":               {"--json"},
			"no baseline update": {"--no-baseline-update"},
			"one file":           {"--target-file=clean/clean.go"},
		} {
			result := lintWith(t, workspace, config, flags...)
			assert.Equal(t, 1, result.ExitCode, "%s: lint saw the new error: %s", name, result.Stdout)
			assert.Equal(t, string(before), string(mustRead(t, saved)), name)
		}
	})

	t.Run("lint-07, lint-20, lint-22 and lint-26 which runs may change the baseline", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict, accepted := acceptedErrorScene(t, workspace, "lint07")
		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
		forgetting := func(t *testing.T) {
			writtenBaseline(t, workspace, "lint07", accepted)
		}

		t.Run("lint-07 a run with --target-file", func(t *testing.T) {
			forgetting(t)
			result := lintWith(t, workspace, strict, "--target-file=clean/clean.go")
			assert.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
			assert.Equal(t, accepted, baselineFilesOf(t, workspace, "lint07"))
		})
		t.Run("lint-26 a run with --no-baseline-update", func(t *testing.T) {
			forgetting(t)
			answer, result := lintAnswer(t, workspace, strict, "--no-baseline-update")
			assert.Equal(t, 0, result.ExitCode)
			require.NotNil(t, onlyProject(t, answer).Delta)
			require.NotNil(t, onlyProject(t, answer).Delta.FixedCount)
			assert.Equal(t, 1, *onlyProject(t, answer).Delta.FixedCount, "the fix was seen")
			assert.Equal(t, accepted, baselineFilesOf(t, workspace, "lint07"))
		})
		t.Run("lint-20 a run on a branch that is not the default one", func(t *testing.T) {
			forgetting(t)
			answer, result := lintAnswer(t, workspace, strict, "--branch=feat")
			assert.Equal(t, 0, result.ExitCode)
			require.NotNil(t, onlyProject(t, answer).Delta)
			require.NotNil(t, onlyProject(t, answer).Delta.FixedCount)
			assert.Equal(t, 1, *onlyProject(t, answer).Delta.FixedCount, "the fix was seen")
			assert.Equal(t, accepted, baselineFilesOf(t, workspace, "lint07"))
		})
		t.Run("lint-22 a run over the whole project on the default branch", func(t *testing.T) {
			forgetting(t)
			answer, result := lintAnswer(t, workspace, strict)
			assert.Equal(t, 0, result.ExitCode)
			require.NotNil(t, onlyProject(t, answer).Delta)
			require.NotNil(t, onlyProject(t, answer).Delta.FixedCount)
			assert.Equal(t, 1, *onlyProject(t, answer).Delta.FixedCount)
			assert.Empty(t, fingerprintsIn(baselineFilesOf(t, workspace, "lint07")["findings"]))
		})
	})

	t.Run("lint-08 a file that no target builds ends with exit code 1", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint08", declaration(gatedProject("lint08", "//clean/...", goTools, strictFindingsGate)))
		changedFile(t, workspace, "clean/orphan.go", "package clean\n")

		builds := lintWith(t, workspace, config, "--no-baseline-update", "--target-file=clean/clean.go")
		orphan := lintWith(t, workspace, config, "--no-baseline-update", "--target-file=clean/orphan.go")

		assert.Equal(t, 0, builds.ExitCode, builds.Stderr)
		assert.Equal(t, 1, orphan.ExitCode, "stdout: %s", orphan.Stdout)
		assert.Contains(t, orphan.Stderr, "no Bazel target builds clean/orphan.go: Gavel does not analyse it, and neither does CI")
	})

	t.Run("lint-09 a file that no analyzer reads is never said to have no findings", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint09", declaration(gatedProject("lint09", "//clean/...", goTools, strictFindingsGate)))
		appendedToFile(t, workspace, "clean/BUILD.bazel", "\nfilegroup(\n    name = \"script\",\n    srcs = [\"tool.py\"],\n)\n")
		changedFile(t, workspace, "clean/tool.py", "print(1)\n")

		goFile := lintWith(t, workspace, config, "--no-baseline-update", "--target-file=clean/clean.go")
		python := lintWith(t, workspace, config, "--no-baseline-update", "--target-file=clean/tool.py")

		assert.Equal(t, 0, goFile.ExitCode, goFile.Stderr)
		assert.Contains(t, goFile.Stdout, "VERDICT: PASS")
		assert.Equal(t, 1, python.ExitCode, "stdout: %s", python.Stdout)
		assert.Contains(t, python.Stderr, "No analyzer of lint09 looks at clean/tool.py: no finding is not a clean file.")
		assert.NotContains(t, python.Stdout+python.Stderr, "No findings in")
		assert.NotContains(t, python.Stdout, "VERDICT: PASS")
	})

	t.Run("lint-10 a coverage rule is shown as not evaluated, never as passed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		gate := strictFindingsGate + "        coverage:\n            min: 80\n"
		config := declared(t, "lint10", declaration(gatedProject("lint10", "//clean/...", goTools, gate)))

		answer, result := lintAnswer(t, workspace, config, "--no-baseline-update")
		asText := lintWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, result.ExitCode, result.Stderr)
		coverage := onlyProject(t, answer).ruling("coverage")
		assert.False(t, coverage.Evaluated)
		assert.Equal(t, "not_evaluated", coverage.State)
		assert.Contains(t, asText.Stdout, "coverage: NOT EVALUATED")
		assert.NotContains(t, asText.Stdout, "coverage: PASS")
	})

	t.Run("lint-11 an architecture rule with no architecture report fails", func(t *testing.T) {
		workspace := usableWorkspace(t)
		gate := strictFindingsGate + "        architecture_violations:\n            max: 0\n"
		withReport := declared(t, "lint11-with", declaration(gatedProject("lint11", "//clean/...", goTools, gate)))
		withoutReport := declared(t, "lint11-without", declaration(gatedProject("lint11", "//clean/...", "go: [golangci-lint]", gate)))

		with, withRun := lintAnswer(t, workspace, withReport, "--no-baseline-update")
		without, withoutRun := lintAnswer(t, workspace, withoutReport, "--no-baseline-update")
		asText := lintWith(t, workspace, withoutReport, "--no-baseline-update")

		assert.Equal(t, 0, withRun.ExitCode, withRun.Stderr)
		assert.Equal(t, "passed", onlyProject(t, with).ruling("architecture").State)
		assert.Equal(t, 1, withoutRun.ExitCode)
		assert.Equal(t, "fail", onlyProject(t, without).Verdict)
		assert.Equal(t, "failed", onlyProject(t, without).ruling("architecture").State)
		assert.Contains(t, asText.Stdout, "architecture: FAIL — no architecture evidence was submitted")
	})

	t.Run("lint-12 more new findings than the gate allows is exit code 1", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint12", declaration(gatedProject("lint12", "//clean/...", goTools, strictFindingsGate)))
		first := lintWith(t, workspace, config)
		require.Equal(t, 0, first.ExitCode, first.Stderr)

		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
		failing := lintWith(t, workspace, config)
		require.NoError(t, os.WriteFile(filepath.Join(workspace, "clean", "clean.go"), []byte(cleanPackageSource), 0o644))
		removed := lintWith(t, workspace, config)

		assert.Equal(t, 1, failing.ExitCode, "stdout: %s", failing.Stdout)
		assert.Contains(t, failing.Stdout, "VERDICT: FAIL")
		assert.Contains(t, failing.Stdout, "1 error (max 0)")
		assert.Equal(t, 0, removed.ExitCode, "stdout: %s", removed.Stdout)
		assert.Contains(t, removed.Stdout, "VERDICT: PASS")
	})

	t.Run("lint-13 and lint-25 what the baseline accepts does not fail the run, unless the run is absolute", func(t *testing.T) {
		workspace := usableWorkspace(t)
		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
		strict := declared(t, "lint13-strict", declaration(gatedProject("lint13", "//clean/...", goTools, strictFindingsGate)))
		before := lintWith(t, workspace, strict, "--no-baseline-update")
		require.Equal(t, 1, before.ExitCode, "without a baseline the error is new: %s", before.Stdout)
		_, accepted := acceptedErrorScene(t, workspace, "lint13")
		require.Equal(t, accepted, baselineFilesOf(t, workspace, "lint13"))

		answer, result := lintAnswer(t, workspace, strict)
		absolute := lintWith(t, workspace, strict, "--absolute", "--no-baseline-update")

		assert.Equal(t, 0, result.ExitCode, "stdout: %s", result.Stdout)
		project := onlyProject(t, answer)
		assert.Equal(t, "pass", project.Verdict)
		require.NotNil(t, project.Delta)
		assert.Equal(t, 0, project.Delta.NewCount)
		assert.Equal(t, 1, project.Delta.ExistingCount)
		assert.Equal(t, 1, absolute.ExitCode, "stdout: %s", absolute.Stdout)
		assert.Contains(t, absolute.Stdout, "1 error (max 0)")
		assert.Contains(t, absolute.Stdout, "Not compared: absolute run")
	})

	t.Run("lint-14 a run cut by --timeout gives no verdict", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict, accepted := acceptedErrorScene(t, workspace, "lint14")
		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)

		completes := lintWith(t, workspace, strict, "--no-baseline-update")
		cut := lintWith(t, workspace, strict, "--timeout=1ms")

		assert.Equal(t, 0, completes.ExitCode, completes.Stderr)
		assert.Contains(t, completes.Stdout, "VERDICT: PASS")
		assert.Equal(t, 1, cut.ExitCode, "stdout: %s", cut.Stdout)
		assert.Contains(t, cut.Stderr, "the time allowed for the run (--timeout) ran out while bazel was working")
		assert.NotContains(t, cut.Stdout, "VERDICT")
		assert.NotContains(t, cut.Stdout, "PASS")
		assert.NotContains(t, cut.Stdout, "FAIL")
		assert.Equal(t, accepted, baselineFilesOf(t, workspace, "lint14"), "the fix was not written: nothing was judged")
	})

	t.Run("lint-15 a baseline file that cannot be read stops the run before it analyses anything", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint15", declaration(gatedProject("lint15", "//clean/...", goTools, strictFindingsGate)))
		first := lintWith(t, workspace, config)
		require.Equal(t, 0, first.ExitCode, first.Stderr)
		findings := filepath.Join(workspace, ".gavel", "baseline", "lint15", "findings")
		require.FileExists(t, findings)
		conflicted := "<<<<<<< HEAD\nabc\tgolangci-lint\tclean/clean.go\n=======\ndef\tgolangci-lint\tclean/clean.go\n>>>>>>> feat\n"
		require.NoError(t, os.WriteFile(findings, []byte(conflicted), 0o644))
		changedFile(t, workspace, "clean/clean.go", sourceThatDoesNotCompile)

		result := lintWith(t, workspace, config)

		assert.Equal(t, 1, result.ExitCode)
		assert.Contains(t, result.Stderr, filepath.Join(".gavel", "baseline", "lint15", "findings"))
		assert.Contains(t, result.Stderr, "line 1 is a merge conflict marker")
		assert.Empty(t, result.Stdout, "nothing was analysed, so there is no verdict and no build error")
		assert.Equal(t, conflicted, baselineFilesOf(t, workspace, "lint15")["findings"])
	})

	t.Run("lint-19 an analyzer that analysed nothing is named", func(t *testing.T) {
		workspace := usableWorkspace(t)
		createdFile(t, workspace, "plain/BUILD.bazel", "filegroup(\n    name = \"data\",\n    srcs = [\"notes.txt\"],\n)\n")
		createdFile(t, workspace, "plain/notes.txt", "nothing for a Go tool\n")
		looking := declared(t, "lint19-go", declaration(gatedProject("lint19", "//clean/...", goTools, strictFindingsGate)))
		blind := declared(t, "lint19-plain", declaration(gatedProject("lint19", "//plain/...", goTools, strictFindingsGate)))

		sees, seesRun := lintAnswer(t, workspace, looking, "--no-baseline-update")
		answer, _ := lintAnswer(t, workspace, blind, "--no-baseline-update")
		asText := lintWith(t, workspace, blind, "--no-baseline-update")

		assert.Equal(t, 0, seesRun.ExitCode, seesRun.Stderr)
		assert.False(t, onlyProject(t, sees).AnalysisIncomplete)
		assert.Empty(t, onlyProject(t, sees).UnanalyzedTools)
		assert.True(t, onlyProject(t, answer).AnalysisIncomplete)
		assert.Equal(t, []string{"golangci-lint", "archtest (go)"}, onlyProject(t, answer).UnanalyzedTools)
		assert.Contains(t, asText.Stdout, "Analysis incomplete — golangci-lint analysed only part of the project: analysed nothing in this project")
	})

	t.Run("lint-21 --target-file given empty is refused", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint21", declaration(gatedProject("lint21", "//clean/...", goTools, strictFindingsGate)))

		for _, empty := range []string{"", "   "} {
			result := lintWith(t, workspace, config, "--no-baseline-update", "--target-file="+empty)
			assert.Equal(t, 1, result.ExitCode, "%q: stdout: %s", empty, result.Stdout)
			assert.Contains(t, result.Stderr, "--target-file was given empty")
			assert.NotContains(t, result.Stdout, "VERDICT")
		}
	})

	t.Run("lint-23 it runs no test", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint23", declaration(gatedProject("lint23", "//clean/...", goTools, strictFindingsGate)))
		changedFile(t, workspace, "clean/clean_test.go", strings.Replace(cleanPackageTest, `t.Fatal("1 + 2 is 3")`, `t.Fatal("this test fails")`, 1)+"\nfunc TestBroken(t *testing.T) { t.Fatal(\"this test fails\") }\n")
		output, exit := runBazel(t, workspace, "test", "//clean:clean_test")
		require.NotZero(t, exit, "the test of the project fails: %s", output)

		answer, result := lintAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, result.ExitCode, "stdout: %s", result.Stdout)
		project := onlyProject(t, answer)
		assert.Equal(t, "pass", project.Verdict)
		assert.Nil(t, project.CoveragePercent)
		assert.Equal(t, "not_evaluated", project.ruling("tests").State, "lint-04: it says that it ran no test")
		assert.False(t, project.ruling("tests").Evaluated)
	})

	t.Run("lint-24 a project with no analyzer is named as skipped", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint24", declaration(
			gatedProject("lint24", "//clean/...", goTools, strictFindingsGate),
			gatedProject("bare", "//slow/...", "{}", strictFindingsGate),
		))

		answer, result := lintAnswer(t, workspace, config, "--no-baseline-update")
		asText := lintWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, result.ExitCode, result.Stderr)
		assert.Equal(t, "lint24", onlyProject(t, answer).Name)
		require.Len(t, answer.Skipped, 1)
		assert.Contains(t, string(answer.Skipped[0]), "bare")
		assert.Contains(t, asText.Stderr, "warning: project bare was skipped: it has no analyzer to run and gavel lint runs no tests")
	})

	t.Run("lint-27 a project that gavel.yaml does not have is an error", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint27", declaration(gatedProject("lint27", "//clean/...", goTools, strictFindingsGate)))

		result := lintWith(t, workspace, config, "--no-baseline-update", "--project=nothere")

		assert.Equal(t, 1, result.ExitCode)
		assert.Contains(t, result.Stderr, `project "nothere" is not declared`)
		assert.Contains(t, result.Stderr, "lint27")
		assert.NotContains(t, result.Stdout, "VERDICT")
	})

	t.Run("lint-28 with --json the standard output is one JSON document, also when the verdict is fail", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint28", declaration(gatedProject("lint28", "//clean/...", goTools, strictFindingsGate)))

		scenes := map[string]struct {
			source  string
			exit    int
			verdict string
		}{
			"pass":           {cleanPackageSource, 0, "pass"},
			"fail":           {sourceWithOneError, 1, "fail"},
			"a broken build": {sourceThatDoesNotCompile, 1, "fail"},
		}
		for name, scene := range scenes {
			changedFile(t, workspace, "clean/clean.go", scene.source)
			result := lintWith(t, workspace, config, "--json", "--no-baseline-update")

			assert.Equal(t, scene.exit, result.ExitCode, name)
			decoder := json.NewDecoder(strings.NewReader(result.Stdout))
			var document lintPromiseAnswer
			require.NoError(t, decoder.Decode(&document), "%s: %s", name, result.Stdout)
			assert.False(t, decoder.More(), "%s: nothing follows the document", name)
			assert.Equal(t, scene.verdict, onlyProject(t, document).Verdict, name)
		}
	})

	t.Run("with a server", func(t *testing.T) {
		server := startLintServer(t)

		t.Run("lint-06 it never sends the run to the server", func(t *testing.T) {
			workspace := usableWorkspace(t)
			config := declared(t, "lint06", declaration(gatedProject("lint06", "//clean/...", goTools, openFindingsGate)))
			server.hasProject(t, "lint06", serverGateRefusingErrs)
			require.Zero(t, server.runsOf(t, "lint06"))

			judged := runGavelInDir(t, workspace, append([]string{"judge", "--config=" + config, "--commit=c1", "--branch=main"}, server.flags()...)...)
			require.Equal(t, 0, judged.ExitCode, "stdout: %s\nstderr: %s", judged.Stdout, judged.Stderr)
			require.Equal(t, 1, server.runsOf(t, "lint06"), "a judge run is sent: the count sees runs")

			changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
			linted := lintWith(t, workspace, config, append(server.flags(), "--commit=c2")...)
			asJSON := lintWith(t, workspace, config, append(server.flags(), "--commit=c3", "--json")...)

			assert.Equal(t, 1, linted.ExitCode, "stdout: %s", linted.Stdout)
			assert.Equal(t, 1, asJSON.ExitCode)
			assert.Equal(t, 1, server.runsOf(t, "lint06"))
		})

		t.Run("lint-16 the run is judged with the gate of the server", func(t *testing.T) {
			workspace := usableWorkspace(t)
			config := declared(t, "lint16", declaration(gatedProject("lint16", "//clean/...", goTools, openFindingsGate)))
			server.hasProject(t, "lint16", serverGateRefusingErrs)
			changedFile(t, workspace, "clean/clean.go", sourceWithOneError)

			local, localRun := lintAnswer(t, workspace, config, "--no-baseline-update")
			answer, result := lintAnswer(t, workspace, config, append(server.flags(), "--no-baseline-update")...)
			asText := lintWith(t, workspace, config, append(server.flags(), "--no-baseline-update")...)

			assert.Equal(t, 0, localRun.ExitCode, "the gate of gavel.yaml accepts the error: %s", localRun.Stdout)
			assert.Equal(t, "gavel.yaml", onlyProject(t, local).GateFrom)
			assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
			project := onlyProject(t, answer)
			assert.Equal(t, "fail", project.Verdict)
			assert.Equal(t, "server", project.GateFrom)
			assert.Contains(t, asText.Stdout, "1 error (max 0)")
		})

		t.Run("lint-04 the draft judged with the gate of the server says that the tests were not evaluated", func(t *testing.T) {
			workspace := usableWorkspace(t)
			config := declared(t, "lint04server", declaration(gatedProject("lint04server", "//clean/...", goTools, openFindingsGate)))
			server.hasProject(t, "lint04server", serverGateRefusingErrs)
			changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)

			answer, result := lintAnswer(t, workspace, config, server.flags()...)
			asText := lintWith(t, workspace, config, server.flags()...)

			assert.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
			project := onlyProject(t, answer)
			assert.Equal(t, "server", project.GateFrom)
			assert.Equal(t, "not_evaluated", project.ruling("tests").State)
			assert.False(t, project.ruling("tests").Evaluated)
			assert.Contains(t, asText.Stdout, "tests: NOT EVALUATED")
			assert.Empty(t, baselineFilesOf(t, workspace, "lint04server"), "a lint with a server writes no baseline")
		})

		t.Run("lint-17 and lint-18 a server that cannot be read fails the run, and a server never lets lint write the baseline", func(t *testing.T) {
			workspace := usableWorkspace(t)
			server.hasProject(t, "lint17", serverGateRefusingErrs)
			strict, accepted := acceptedErrorScene(t, workspace, "lint17")
			changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
			dead := []string{"--server=http://" + freeAddress(t), "--token=" + server.token}
			wrongToken := []string{"--server=" + server.url, "--token=gav_not_a_token"}

			offline := lintWith(t, workspace, strict, "--no-baseline-update")
			asked := lintWith(t, workspace, strict, server.flags()...)
			unreachable := lintWith(t, workspace, strict, dead...)
			refused := lintWith(t, workspace, strict, wrongToken...)

			assert.Equal(t, 0, offline.ExitCode, "the local baseline is good: %s", offline.Stderr)
			assert.Contains(t, offline.Stdout, "VERDICT: PASS")
			assert.Equal(t, 0, asked.ExitCode, "stdout: %s\nstderr: %s", asked.Stdout, asked.Stderr)
			assert.Contains(t, asked.Stdout, "judged with the quality gate of "+server.url)
			for name, failed := range map[string]gavelResult{"unreachable": unreachable, "refused": refused} {
				assert.Equal(t, 1, failed.ExitCode, name)
				assert.Contains(t, failed.Stderr, "the quality gate on the server could not be read", name)
				assert.NotContains(t, failed.Stdout, "VERDICT", name)
			}
			assert.Contains(t, unreachable.Stderr, "connection refused")
			assert.Equal(t, accepted, baselineFilesOf(t, workspace, "lint17"))
		})
	})

	t.Run("lint-29 the SARIF file has one run for each linter that looked, also when it found nothing", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint29", declaration(gatedProject("lint29", "//clean/...", "go: [golangci-lint, dddcheck]", strictFindingsGate)))
		type sarifRun struct {
			Tool struct {
				Driver struct {
					Name string `json:"name"`
				} `json:"driver"`
			} `json:"tool"`
			Results []json.RawMessage `json:"results"`
		}
		resultsOf := func(t *testing.T) map[string]int {
			t.Helper()
			output := filepath.Join(t.TempDir(), "out.sarif")
			result := lintWith(t, workspace, config, "--no-baseline-update", "--output-sarif="+output)
			require.Contains(t, []int{0, 1}, result.ExitCode, result.Stderr)
			var document struct {
				Runs []sarifRun `json:"runs"`
			}
			require.NoError(t, json.Unmarshal(mustRead(t, output), &document))
			counts := map[string]int{}
			for _, run := range document.Runs {
				counts[run.Tool.Driver.Name] = len(run.Results)
			}
			require.Len(t, counts, len(document.Runs), "one run for each linter")
			return counts
		}

		assert.Equal(t, map[string]int{"golangci-lint": 0, "dddcheck": 0}, resultsOf(t))

		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
		assert.Equal(t, map[string]int{"golangci-lint": 1, "dddcheck": 0}, resultsOf(t))
	})

	t.Run("lint-30 with --summary the findings are not listed one by one", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "lint30", declaration(gatedProject("lint30", "//clean/...", goTools, strictFindingsGate)))
		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)

		listed := lintWith(t, workspace, config, "--no-baseline-update")
		summary := lintWith(t, workspace, config, "--no-baseline-update", "--summary")

		require.Contains(t, listed.Stdout, "clean/clean.go", "the findings are listed without --summary")
		assert.Equal(t, 1, summary.ExitCode)
		assert.Contains(t, summary.Stdout, "VERDICT: FAIL")
		assert.Contains(t, summary.Stdout, "1 new")
		assert.Contains(t, summary.Stdout, "code_quality: FAIL")
		assert.NotContains(t, summary.Stdout, "clean/clean.go")
		assert.NotContains(t, summary.Stdout, "errcheck")
	})
}
