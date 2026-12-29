//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

	"github.com/usegavel/gavel/apps/server/internal/servertest"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

const (
	adminEmail    = "admin@gavel.local"
	adminPassword = servertest.SeedAdminPassword
	newPassword   = "e2e-test-password-123!"
)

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
			t.Fatal("could not find project root")
		}
		dir = parent
	}
}

func serverBinary(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("GAVEL_SERVER_BINARY"); bin != "" {
		if _, err := os.Stat(bin); err == nil {
			return bin
		}
		t.Skipf("GAVEL_SERVER_BINARY not found: %s", bin)
	}
	root := projectRoot(t)
	out, err := exec.Command("bazel", "cquery", "//apps/server/cmd/gavel-server", "--output=files").Output()
	if err == nil {
		bin := filepath.Join(root, strings.TrimSpace(string(out)))
		if _, err := os.Stat(bin); err == nil {
			return bin
		}
	}
	t.Skip("gavel-server binary not found")
	return ""
}

func gavelBinary(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("GAVEL_BINARY"); bin != "" {
		if _, err := os.Stat(bin); err == nil {
			return bin
		}
		t.Skipf("GAVEL_BINARY not found: %s", bin)
	}
	root := projectRoot(t)
	out, err := exec.Command("bazel", "cquery", "//apps/cli/cmd/gavel", "--output=files").Output()
	if err == nil {
		bin := filepath.Join(root, strings.TrimSpace(string(out)))
		if _, err := os.Stat(bin); err == nil {
			return bin
		}
	}
	t.Skip("gavel binary not found")
	return ""
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return port
}

type serverInstance struct {
	URL  string
	cmd  *exec.Cmd
	port int
	db   *database.DB
}

func startRealServer(t *testing.T) *serverInstance {
	t.Helper()
	return startServerOn(t, testkit.TestDSN(t), servertest.SeededDB(t))
}

func startServerOn(t *testing.T, dsn string, db *database.DB) *serverInstance {
	t.Helper()

	bin := serverBinary(t)
	port := freePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	url := fmt.Sprintf("http://%s", addr)

	cmd := exec.Command(bin, "serve")
	cmd.Env = []string{
		fmt.Sprintf("GAVEL_DATABASE_URL=%s", dsn),
		fmt.Sprintf("GAVEL_ADDR=%s", addr),
		"GAVEL_SECURE_COOKIES=false",
		fmt.Sprintf("HOME=%s", os.Getenv("HOME")),
		fmt.Sprintf("PATH=%s", os.Getenv("PATH")),
	}
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	require.NoError(t, cmd.Start(), "start gavel-server")

	t.Cleanup(func() {
		if cmd.Process != nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		if ctx.Err() != nil {
			t.Fatal("server did not become ready within 30s")
		}
		resp, err := http.Get(url + "/api/v1/health")
		if err == nil && resp.StatusCode == 200 {
			resp.Body.Close()
			break
		}
		time.Sleep(200 * time.Millisecond)
	}

	return &serverInstance{URL: url, cmd: cmd, port: port, db: db}
}

func adminSession(t *testing.T, serverURL string) *http.Cookie {
	t.Helper()
	client := &http.Client{Jar: nil}

	cookie := login(t, client, serverURL, adminEmail, adminPassword)

	changePwBody := fmt.Sprintf(`{"current_password":"%s","new_password":"%s"}`, adminPassword, newPassword)
	req, _ := http.NewRequest("POST", serverURL+"/api/v1/me/password", bytes.NewBufferString(changePwBody))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	resp, err := client.Do(req)
	require.NoError(t, err)
	resp.Body.Close()

	return login(t, client, serverURL, adminEmail, newPassword)
}

func settledSession(t *testing.T, serverURL, email, temporary string) *http.Cookie {
	t.Helper()
	client := &http.Client{}
	cookie := login(t, client, serverURL, email, temporary)
	status, body := sendJSON(t, http.MethodPost, serverURL+"/api/v1/me/password",
		fmt.Sprintf(`{"current_password":"%s","new_password":"%s"}`, temporary, newPassword), cookie, "")
	require.Equal(t, 204, status, string(body))
	return login(t, client, serverURL, email, newPassword)
}

func createToken(t *testing.T, serverURL string, cookie *http.Cookie, scopes string) string {
	t.Helper()
	status, body := sendJSON(t, http.MethodPost, serverURL+"/api/v1/me/tokens",
		fmt.Sprintf(`{"name":"e2e","scopes":%s}`, scopes), cookie, "")
	require.Equal(t, 201, status, "token creation should succeed: %s", body)

	var tokenResult struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(body, &tokenResult))
	require.NotEmpty(t, tokenResult.Token)
	return tokenResult.Token
}

func issueToken(t *testing.T, serverURL string) string {
	t.Helper()
	return createToken(t, serverURL, adminSession(t, serverURL), `["ingest","project_sync"]`)
}

func issueReadToken(t *testing.T, serverURL string) string {
	t.Helper()
	return createToken(t, serverURL, adminSession(t, serverURL), `["read"]`)
}

func issueSubmitAndReadTokens(t *testing.T, serverURL string) (submits, reads string) {
	t.Helper()
	session := adminSession(t, serverURL)
	return createToken(t, serverURL, session, `["ingest","project_sync"]`), createToken(t, serverURL, session, `["read"]`)
}

func sendJSON(t *testing.T, method, url, body string, cookie *http.Cookie, bearer string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewBufferString(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var buf bytes.Buffer
	_, err = buf.ReadFrom(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, buf.Bytes()
}

func login(t *testing.T, client *http.Client, serverURL, email, password string) *http.Cookie {
	t.Helper()
	body := fmt.Sprintf(`{"email":"%s","password":"%s"}`, email, password)
	resp, err := client.Post(serverURL+"/api/v1/sessions", "application/json", bytes.NewBufferString(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode, "login should succeed for %s", email)

	for _, c := range resp.Cookies() {
		if c.Name == "gavel_session" {
			return c
		}
	}
	t.Fatal("no session cookie returned")
	return nil
}

func runGavel(t *testing.T, dir string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	t.Cleanup(cancel)

	cmd := exec.CommandContext(ctx, gavelBinary(t), args...)
	cmd.Dir = dir
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "BUILD_WORKSPACE_DIRECTORY=") {
			env = append(env, e)
		}
	}
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	err := cmd.Run()
	exitCode = 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	return outBuf.String(), errBuf.String(), exitCode
}

func TestServer_HealthEndpoint(t *testing.T) {
	srv := startRealServer(t)

	resp, err := http.Get(srv.URL + "/api/v1/health")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, 200, resp.StatusCode)
}

func TestServer_AdminBootstrap(t *testing.T) {
	srv := startRealServer(t)
	token := issueToken(t, srv.URL)
	assert.True(t, strings.HasPrefix(token, "gav_"), "token should have gav_ prefix")
}

func TestServer_CLIJudgeSubmitsToServer(t *testing.T) {
	srv := startRealServer(t)
	token := issueToken(t, srv.URL)

	root := projectRoot(t)
	workspace := filepath.Join(root, "examples", "go-repo")

	stdout, stderr, exitCode := runGavel(t, workspace,
		"judge", "--project=api-gateway",
		"--server="+srv.URL, "--token="+token)

	assert.True(t, exitCode == 0 || exitCode == 1,
		"judge should produce a verdict; stdout: %s\nstderr: %s", stdout, stderr)
	assert.NotContains(t, stderr, "server submission failed")
}

func gavelspaceProjectKeys(t *testing.T, serverURL, readToken, name string) (int, []string) {
	t.Helper()
	status, body := sendJSON(t, http.MethodGet, serverURL+"/api/v1/gavelspaces/"+name, "", nil, readToken)
	if status != http.StatusOK {
		return status, nil
	}
	var detail struct {
		Projects []struct {
			Key string `json:"key"`
		} `json:"projects"`
	}
	require.NoError(t, json.Unmarshal(body, &detail))
	keys := make([]string, 0, len(detail.Projects))
	for _, project := range detail.Projects {
		keys = append(keys, project.Key)
	}
	return status, keys
}

func TestServer_JudgeLeavesTheGavelspaceOfGavelYamlWithItsProjectsOnTheServer(t *testing.T) {
	srv := startRealServer(t)
	token, readToken := issueSubmitAndReadTokens(t, srv.URL)
	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	status, _ := gavelspaceProjectKeys(t, srv.URL, readToken, "example-go-repo")
	require.Equal(t, http.StatusNotFound, status, "the gavelspace must not exist before the run")

	stdout, stderr, exitCode := runGavel(t, workspace,
		"judge", "--project=api-gateway", "--branch=main",
		"--server="+srv.URL, "--token="+token)
	require.True(t, exitCode == 0 || exitCode == 1, "judge should produce a verdict; stdout: %s\nstderr: %s", stdout, stderr)

	status, keys := gavelspaceProjectKeys(t, srv.URL, readToken, "example-go-repo")
	require.Equal(t, http.StatusOK, status, "the run must leave the gavelspace on the server")
	assert.Equal(t, []string{"api-gateway"}, keys)
}

type filedPleading struct {
	ID         string  `json:"id"`
	Number     int     `json:"number"`
	Title      string  `json:"title"`
	ProjectKey string  `json:"project_key"`
	CommitSHA  string  `json:"commit_sha"`
	CaseFileID *string `json:"case_file_id"`
}

func listedPleadings(t *testing.T, serverURL, readToken string) []filedPleading {
	t.Helper()
	status, body := sendJSON(t, http.MethodGet, serverURL+"/api/v1/pleadings", "", nil, readToken)
	require.Equal(t, http.StatusOK, status, string(body))
	var page struct {
		Items []filedPleading `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &page))
	return page.Items
}

func TestServer_APullRequestJudgedInTwoRunsOfTwoCommitsIsOneRecordWithTheLastRun(t *testing.T) {
	srv := startRealServer(t)
	token, readToken := issueSubmitAndReadTokens(t, srv.URL)
	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")
	judgeCommit := func(commit, title string) {
		stdout, stderr, exitCode := runGavel(t, workspace,
			"judge", "--project=api-gateway", "--branch=feature", "--commit="+commit,
			"--server="+srv.URL, "--token="+token,
			"--pr-number=5", "--pr-title="+title, "--pr-author=ana", "--pr-target=main")
		require.True(t, exitCode == 0 || exitCode == 1, "judge should produce a verdict; stdout: %s\nstderr: %s", stdout, stderr)
		require.NotContains(t, stderr, "failed to file pleading")
	}

	judgeCommit("1111111111111111111111111111111111111111", "First push")
	judgeCommit("2222222222222222222222222222222222222222", "Second push")

	items := listedPleadings(t, srv.URL, readToken)
	require.Len(t, items, 1, "the same number is one pull request")
	assert.Equal(t, 5, items[0].Number)
	assert.Equal(t, "Second push", items[0].Title)
	assert.Equal(t, "2222222222222222222222222222222222222222", items[0].CommitSHA)
	assert.Equal(t, "api-gateway", items[0].ProjectKey)
	require.NotNil(t, items[0].CaseFileID, "the pull request points at the run it was judged on")
}

func TestServer_APullRequestJudgedInACheckoutWithoutABranchIsFiledUnderTheBranchOfItsSource(t *testing.T) {
	srv := startRealServer(t)
	token, readToken := issueSubmitAndReadTokens(t, srv.URL)
	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	stdout, stderr, exitCode := runGavel(t, workspace,
		"judge", "--project=api-gateway", "--branch=HEAD", "--commit=4444444444444444444444444444444444444444",
		"--server="+srv.URL, "--token="+token,
		"--pr-number=8", "--pr-title=Detached", "--pr-author=ana", "--pr-branch=feature", "--pr-target=main")
	require.True(t, exitCode == 0 || exitCode == 1, "judge should produce a verdict; stdout: %s\nstderr: %s", stdout, stderr)
	require.NotContains(t, stderr, "failed to file pleading")

	items := listedPleadings(t, srv.URL, readToken)
	require.Len(t, items, 1)
	assert.Equal(t, 8, items[0].Number)
	require.NotNil(t, items[0].CaseFileID, "the run recorded under HEAD stands behind it")
}

func TestServer_JudgeWithATokenThatMayNotDeclareStillJudges(t *testing.T) {
	srv := startRealServer(t)
	session := adminSession(t, srv.URL)
	setup := createToken(t, srv.URL, session, `["ingest","project_sync"]`)
	ingestOnly := createToken(t, srv.URL, session, `["ingest"]`)
	readToken := createToken(t, srv.URL, session, `["read"]`)
	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	_, _, first := runGavel(t, workspace, "judge", "--project=api-gateway", "--branch=main", "--server="+srv.URL, "--token="+setup)
	require.True(t, first == 0 || first == 1)
	status, _ := sendJSON(t, http.MethodDelete, srv.URL+"/api/v1/gavelspaces/example-go-repo", "", session, "")
	require.Equal(t, http.StatusNoContent, status)

	stdout, stderr, exitCode := runGavel(t, workspace, "judge", "--project=api-gateway", "--branch=main", "--server="+srv.URL, "--token="+ingestOnly)

	require.True(t, exitCode == 0 || exitCode == 1, "judge should produce a verdict; stdout: %s\nstderr: %s", stdout, stderr)
	assert.NotContains(t, stderr, "level=WARN msg=\"could not declare")
	gone, _ := gavelspaceProjectKeys(t, srv.URL, readToken, "example-go-repo")
	assert.Equal(t, http.StatusNotFound, gone, "a token without project_sync declares nothing")
}

func TestServer_TrendsAfterJudge(t *testing.T) {
	srv := startRealServer(t)
	token, readToken := issueSubmitAndReadTokens(t, srv.URL)

	root := projectRoot(t)
	workspace := filepath.Join(root, "examples", "go-repo")

	_, _, exitCode := runGavel(t, workspace,
		"judge", "--project=api-gateway", "--branch=main",
		"--server="+srv.URL, "--token="+token)
	require.True(t, exitCode == 0 || exitCode == 1)

	text, textStderr, textExit := runGavel(t, workspace,
		"trends", "--project=api-gateway",
		"--server="+srv.URL, "--token="+readToken)
	require.Equal(t, 0, textExit, "trends should succeed; stderr: %s", textStderr)
	assert.Contains(t, text, "api-gateway")

	stdout, _, trendsExit := runGavel(t, workspace,
		"trends", "--project=api-gateway",
		"--server="+srv.URL, "--token="+readToken, "--json")
	require.Equal(t, 0, trendsExit, "trends should succeed")

	trends := trendsOf(t, stdout)
	require.NotEmpty(t, trends.Runs, "should have at least 1 history entry")
	assert.Contains(t, trends.Runs[0], "commit_sha")
	assert.Contains(t, trends.Runs[0], "verdict_outcome")
	assert.Contains(t, trends.Runs[0], "total_findings")
	assert.EqualValues(t, trends.Runs[0]["total_findings"], trends.Summary.Findings.Latest)
}

func TestServer_BaselineTracking(t *testing.T) {
	srv := startRealServer(t)
	token, readToken := issueSubmitAndReadTokens(t, srv.URL)

	root := projectRoot(t)
	workspace := filepath.Join(root, "examples", "go-repo")

	_, _, exit1 := runGavel(t, workspace,
		"judge", "--project=api-gateway", "--branch=main", "--commit=aaa111",
		"--server="+srv.URL, "--token="+token)
	require.True(t, exit1 == 0 || exit1 == 1)

	_, _, exit2 := runGavel(t, workspace,
		"judge", "--project=api-gateway", "--branch=main", "--commit=bbb222",
		"--server="+srv.URL, "--token="+token)
	require.True(t, exit2 == 0 || exit2 == 1)

	stdout, _, trendsExit := runGavel(t, workspace,
		"trends", "--project=api-gateway",
		"--server="+srv.URL, "--token="+readToken, "--json")
	require.Equal(t, 0, trendsExit)

	trends := trendsOf(t, stdout)
	assert.GreaterOrEqual(t, len(trends.Runs), 2, "should have 2 history entries after 2 judges")
	assert.Equal(t, len(trends.Runs), trends.Summary.Runs)
}

type trendsAnswer struct {
	Runs    []map[string]any `json:"runs"`
	Summary struct {
		Runs     int `json:"runs"`
		Findings struct {
			Latest int `json:"latest"`
		} `json:"findings"`
	} `json:"summary"`
}

func trendsOf(t *testing.T, stdout string) trendsAnswer {
	t.Helper()
	var answer trendsAnswer
	require.NoError(t, json.Unmarshal([]byte(stdout), &answer))
	return answer
}

func TestServer_LintAutoCreatesProject(t *testing.T) {
	srv := startRealServer(t)
	token := issueToken(t, srv.URL)

	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	stdout, stderr, exitCode := runGavel(t, workspace,
		"lint", "--project=api-gateway",
		"--server="+srv.URL, "--token="+token)

	require.True(t, exitCode == 0 || exitCode == 1,
		"lint should run; stdout: %s\nstderr: %s", stdout, stderr)
	assert.NotContains(t, stderr, "server submission failed",
		"project should be auto-created on server")
}

func TestServer_TrendsRequiresProject(t *testing.T) {
	srv := startRealServer(t)
	token := issueToken(t, srv.URL)

	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	stdout, stderr, exitCode := runGavel(t, workspace,
		"trends", "--server="+srv.URL, "--token="+token)

	assert.NotEqual(t, 0, exitCode)
	assert.Contains(t, stderr+stdout, "project")
}

func TestServer_TrendsNeedsTheReadScope(t *testing.T) {
	srv := startRealServer(t)
	token := issueToken(t, srv.URL)

	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	_, _, judgeExit := runGavel(t, workspace,
		"judge", "--project=api-gateway", "--branch=main",
		"--server="+srv.URL, "--token="+token)
	require.True(t, judgeExit == 0 || judgeExit == 1)

	_, stderr, exitCode := runGavel(t, workspace,
		"trends", "--project=api-gateway",
		"--server="+srv.URL, "--token="+token)

	assert.NotEqual(t, 0, exitCode)
	assert.Contains(t, stderr, "read scope")
}

func TestServer_TrendsShowsOtherBranchesOnlyWhenAsked(t *testing.T) {
	srv := startRealServer(t)
	token, readToken := issueSubmitAndReadTokens(t, srv.URL)

	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	_, _, judgeExit := runGavel(t, workspace,
		"judge", "--project=api-gateway", "--branch=HEAD",
		"--server="+srv.URL, "--token="+token)
	require.True(t, judgeExit == 0 || judgeExit == 1)

	onDefault, _, defaultExit := runGavel(t, workspace,
		"trends", "--project=api-gateway",
		"--server="+srv.URL, "--token="+readToken)
	require.Equal(t, 0, defaultExit)
	assert.Contains(t, onDefault, "No analysis history")
	assert.Contains(t, onDefault, "--all-branches")

	onAll, _, allExit := runGavel(t, workspace,
		"trends", "--project=api-gateway", "--all-branches",
		"--server="+srv.URL, "--token="+readToken)
	require.Equal(t, 0, allExit)
	assert.Contains(t, onAll, "all branches")
	assert.Contains(t, onAll, "HEAD")
}

func TestServer_TrendsFailsForUnknownProject(t *testing.T) {
	srv := startRealServer(t)
	token := issueReadToken(t, srv.URL)

	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	_, _, exitCode := runGavel(t, workspace,
		"trends", "--project=nonexistent",
		"--server="+srv.URL, "--token="+token)

	assert.NotEqual(t, 0, exitCode)
}

type judgeDelta struct {
	NewViolations      int `json:"new_violations_count"`
	ExistingViolations int `json:"existing_violations_count"`
}

type judgedProject struct {
	Violations int         `json:"violations_count"`
	Delta      *judgeDelta `json:"delta"`
}

func judgeAgainst(t *testing.T, workspace, serverURL, token, commit string) judgedProject {
	t.Helper()
	stdout, stderr, exitCode := runGavel(t, workspace,
		"judge", "--project=api-gateway", "--commit="+commit, "--json",
		"--server="+serverURL, "--token="+token)
	require.True(t, exitCode == 0 || exitCode == 1, "judge should produce a verdict; stdout: %s\nstderr: %s", stdout, stderr)
	require.NotContains(t, stderr, "server submission failed")

	var parsed struct {
		Projects []judgedProject `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout: %s", stdout)
	require.Len(t, parsed.Projects, 1)
	return parsed.Projects[0]
}

func TestServer_ArchitectureViolationsAreKnownToTheServerBaseline(t *testing.T) {
	srv := startRealServer(t)
	token := issueToken(t, srv.URL)
	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")

	first := judgeAgainst(t, workspace, srv.URL, token, "aaa111")
	require.Positive(t, first.Violations, "the example must have architecture violations for this test to mean anything")
	assert.Nil(t, first.Delta, "the first run has no baseline to be compared with")
	second := judgeAgainst(t, workspace, srv.URL, token, "bbb222")

	require.NotNil(t, second.Delta, "the second run is compared with the baseline of the first")
	assert.Equal(t, 0, second.Delta.NewViolations, "a violation recorded by the first run is not new in the second")
	assert.Equal(t, first.Violations, second.Delta.ExistingViolations,
		"the second run knows every violation the first run saw")

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/projects/api-gateway/baseline", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var baseline struct {
		ArchitectureIDs   []string `json:"architecture_ids"`
		ArchitectureKnown bool     `json:"architecture_known"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&baseline))
	assert.True(t, baseline.ArchitectureKnown, "the server baseline records the architecture violations")
	assert.Len(t, baseline.ArchitectureIDs, first.Violations)
}

func TestServer_IngestTokenOwnedByAdminCannotAdminister(t *testing.T) {
	srv := startRealServer(t)
	api := srv.URL + "/api/v1"
	cookie := adminSession(t, srv.URL)

	status, body := sendJSON(t, http.MethodPost, api+"/projects", `{"key":"guarded","name":"Guarded"}`, cookie, "")
	require.Equal(t, 201, status, string(body))
	var project struct {
		ProjectID string `json:"project_id"`
	}
	require.NoError(t, json.Unmarshal(body, &project))

	gate := `{"rules":[]}`
	user := `{"email":"intruder@example.com","display_name":"Intruder","password":"intruder-password-1!"}`
	token := `{"name":"escalated","scopes":["admin"]}`

	status, body = sendJSON(t, http.MethodPut, api+"/projects/guarded/quality-gate", gate, cookie, "")
	require.Equal(t, 204, status, "the administrator session may replace the gate: %s", body)

	ingestOnly := createToken(t, srv.URL, cookie, `["ingest"]`)

	for name, request := range map[string]struct{ method, path, body string }{
		"replace a quality gate": {http.MethodPut, "/projects/guarded/quality-gate", gate},
		"create a user":          {http.MethodPost, "/admin/users", user},
		"create a token":         {http.MethodPost, "/me/tokens", token},
	} {
		status, body := sendJSON(t, request.method, api+request.path, request.body, nil, ingestOnly)
		assert.Equal(t, 403, status, "an ingest token must not %s: %s", name, body)
	}

	status, body = sendJSON(t, http.MethodPost, api+"/casefiles",
		fmt.Sprintf(`{"project_id":"%s","commit_sha":"abc123","branch":"main"}`, project.ProjectID), nil, ingestOnly)
	assert.Equal(t, 201, status, "an ingest token still opens a case file: %s", body)
}

func TestServer_ReadOnlyUsersCannotSubmitResults(t *testing.T) {
	srv := startRealServer(t)
	api := srv.URL + "/api/v1"
	adminCookie := adminSession(t, srv.URL)

	status, body := sendJSON(t, http.MethodPost, api+"/projects", `{"key":"readonly","name":"Read only"}`, adminCookie, "")
	require.Equal(t, 201, status, string(body))
	var project struct {
		ProjectID string `json:"project_id"`
	}
	require.NoError(t, json.Unmarshal(body, &project))
	openCaseFile := fmt.Sprintf(`{"project_id":"%s","commit_sha":"abc123","branch":"main"}`, project.ProjectID)

	for _, email := range []string{"viewer@example.com", "former@example.com"} {
		role := "viewer"
		if email == "former@example.com" {
			role = "admin"
		}
		status, body = sendJSON(t, http.MethodPost, api+"/admin/users",
			fmt.Sprintf(`{"email":"%s","display_name":"User","password":"e2e-user-password-1!","role":"%s"}`, email, role), adminCookie, "")
		require.Equal(t, 201, status, string(body))
	}

	viewerCookie := settledSession(t, srv.URL, "viewer@example.com", "e2e-user-password-1!")
	formerCookie := settledSession(t, srv.URL, "former@example.com", "e2e-user-password-1!")
	formerToken := createToken(t, srv.URL, formerCookie, `["ingest"]`)

	status, body = sendJSON(t, http.MethodPost, api+"/casefiles", openCaseFile, nil, formerToken)
	require.Equal(t, 201, status, "an administrator's ingest token opens a case file: %s", body)

	_, err := srv.db.ExecContext(context.Background(), "UPDATE iam_users SET role = 'viewer' WHERE email = 'former@example.com'")
	require.NoError(t, err)

	status, body = sendJSON(t, http.MethodPost, api+"/casefiles", openCaseFile, viewerCookie, "")
	assert.Equal(t, 403, status, "a viewer session must not open a case file: %s", body)

	status, body = sendJSON(t, http.MethodPost, api+"/casefiles", openCaseFile, nil, formerToken)
	assert.Equal(t, 403, status, "the token of a user who became a viewer must not open a case file: %s", body)
}

type judgedRuling struct {
	Subtype string `json:"subtype"`
	Passed  bool   `json:"passed"`
}

type judgedVerdict struct {
	Verdict   string         `json:"verdict"`
	JudgedBy  string         `json:"judged_by"`
	GateFrom  string         `json:"gate_from"`
	ServerURL string         `json:"server_url"`
	Rulings   []judgedRuling `json:"rulings"`
}

func judgedVerdictOf(t *testing.T, workspace string, args ...string) judgedVerdict {
	t.Helper()
	stdout, stderr, exitCode := runGavel(t, workspace, append([]string{"judge", "--project=api-gateway", "--json"}, args...)...)
	require.True(t, exitCode == 0 || exitCode == 1, "judge should produce a verdict; stdout: %s\nstderr: %s", stdout, stderr)
	var parsed struct {
		Projects []judgedVerdict `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout: %s", stdout)
	require.Len(t, parsed.Projects, 1)
	return parsed.Projects[0]
}

func gateBody(maxErrors, minCoverage, maxViolations int) string {
	return fmt.Sprintf(`{"rules":[
		{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":%d,"max_warning":1000000,"max_note":1000000}}},
		{"subtype":"coverage","strategy":{"type":"min_percentage","min_percentage":{"min":%d}}},
		{"subtype":"architecture","strategy":{"type":"max_violations","max_violations":{"max":%d}}}]}`, maxErrors, minCoverage, maxViolations)
}

func TestServer_ADraftIsJudgedWithTheGateOfTheServerLikeTheRunThatIsSent(t *testing.T) {
	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")
	lenientYaml := filepath.Join(t.TempDir(), "lenient.yaml")
	require.NoError(t, os.WriteFile(lenientYaml, []byte(`name: example-go-repo
projects:
    - name: api-gateway
      pattern: //...
      tooling:
        go: [golangci-lint, archtest]
      quality_gate:
        findings:
            max_error: 1000000
        coverage:
            min: 0
        architecture_violations:
            max: 1000000
`), 0o644))

	tests := map[string]struct {
		serverGate  string
		config      string
		wantVerdict string
	}{
		"the server accepts what gavel.yaml would refuse": {serverGate: gateBody(1000000, 0, 1000000), wantVerdict: "pass"},
		"the server refuses what gavel.yaml would accept": {serverGate: gateBody(0, 100, 0), config: lenientYaml, wantVerdict: "fail"},
	}
	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			srv := startRealServer(t)
			session := adminSession(t, srv.URL)
			token := createToken(t, srv.URL, session, `["ingest","project_sync"]`)
			configArgs := []string{}
			if testCase.config != "" {
				configArgs = []string{"--config=" + testCase.config}
			}
			judgedBy := func(extra ...string) judgedVerdict {
				args := append(append([]string{"--server=" + srv.URL, "--token=" + token}, configArgs...), extra...)
				return judgedVerdictOf(t, workspace, args...)
			}

			judgedBy("--commit=aaa111")
			status, body := sendJSON(t, http.MethodPut, srv.URL+"/api/v1/projects/api-gateway/quality-gate", testCase.serverGate, session, "")
			require.Equal(t, 204, status, string(body))

			draft := judgedBy("--no-baseline-update")
			sent := judgedBy("--commit=bbb222")

			assert.Equal(t, "local", draft.JudgedBy)
			assert.Equal(t, "server", sent.JudgedBy)
			assert.Equal(t, "server", draft.GateFrom)
			assert.Equal(t, srv.URL, draft.ServerURL)
			assert.Equal(t, testCase.wantVerdict, sent.Verdict, "the run that is sent is judged with the gate of the server")
			assert.Equal(t, sent.Verdict, draft.Verdict, "a draft says what CI will say")
			assert.Equal(t, sent.Rulings, draft.Rulings, "and rule by rule")
		})
	}
}
