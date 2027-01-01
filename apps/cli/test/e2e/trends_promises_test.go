//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	otherOrganization         = "orgb"
	otherOrganizationPassword = "Organization-b-password-123!"
	firstPasswordOfOther      = "Temporary-password-123!"
	trendsClockStart          = "2026-01-01T00:00:00Z"
)

type trendsServer struct {
	lintPromiseServer
	dsn        string
	ingest     string
	readOnly   string
	ingestOnly string
	otherRead  string
	ticks      *int
}

func (server trendsServer) mintToken(t *testing.T, session *http.Cookie, scopes string) string {
	t.Helper()
	status, body := serverCall(t, http.MethodPost, server.url+"/api/v1/me/tokens", fmt.Sprintf(`{"name":"trends-%s","scopes":[%s]}`, strings.ReplaceAll(scopes, `"`, ""), scopes), session, "")
	require.Equal(t, http.StatusCreated, status, string(body))
	var created struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(body, &created))
	require.NotEmpty(t, created.Token)
	return created.Token
}

func startTrendsServer(t *testing.T) trendsServer {
	t.Helper()
	address := freeAddress(t)
	url := "http://" + address
	dsn := databaseOfItsOwn(t, "trendspromises")
	cmd := exec.Command(serverBinaryPath(t), "serve")
	cmd.Env = []string{
		"GAVEL_DATABASE_URL=" + dsn,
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
	waitForServer(t, url)

	first := sessionOf(t, url, serverAdminFirst)
	status, body := serverCall(t, http.MethodPost, url+"/api/v1/me/password",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, serverAdminFirst, serverAdminPassword), first, "")
	require.Equal(t, http.StatusNoContent, status, string(body))
	session := sessionOf(t, url, serverAdminPassword)
	server := trendsServer{lintPromiseServer: lintPromiseServer{url: url, session: session}, dsn: dsn, ticks: new(int)}
	server.token = server.mintToken(t, session, `"ingest","project_sync"`)
	server.ingest = server.mintToken(t, session, `"ingest","read"`)
	server.readOnly = server.mintToken(t, session, `"read"`)
	server.ingestOnly = server.mintToken(t, session, `"ingest"`)
	server.otherRead = server.otherOrganizationToken(t)
	return server
}

func waitForServer(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(serverStartLimit)
	for {
		response, err := http.Get(url + "/api/v1/health")
		if err == nil {
			ready := response.StatusCode == http.StatusOK
			response.Body.Close()
			if ready {
				return
			}
		}
		require.True(t, time.Now().Before(deadline), "the server was not ready within %s", serverStartLimit)
		time.Sleep(serverPollEvery)
	}
}

func (server trendsServer) otherOrganizationToken(t *testing.T) string {
	t.Helper()
	provision := exec.Command(serverBinaryPath(t), "tenant", "provision", "--slug", otherOrganization, "--display-name", otherOrganization,
		"--admin-email", "boss@"+otherOrganization+".test", "--admin-password", firstPasswordOfOther)
	provision.Env = []string{"GAVEL_DATABASE_URL=" + server.dsn, "HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH")}
	output, err := provision.CombinedOutput()
	require.NoError(t, err, string(output))
	signIn := func(password string) *http.Cookie {
		status, body, cookies := signedIn(t, server.url, otherOrganization, "boss@"+otherOrganization+".test", password)
		require.Equal(t, http.StatusOK, status, string(body))
		for _, cookie := range cookies {
			if cookie.Name == "gavel_session" {
				return cookie
			}
		}
		t.Fatal("no session cookie")
		return nil
	}
	first := signIn(firstPasswordOfOther)
	status, body := serverCall(t, http.MethodPost, server.url+"/api/v1/me/password",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, firstPasswordOfOther, otherOrganizationPassword), first, "")
	require.Equal(t, http.StatusNoContent, status, string(body))
	return server.mintToken(t, signIn(otherOrganizationPassword), `"read"`)
}

func signedIn(t *testing.T, url, tenant, email, password string) (int, []byte, []*http.Cookie) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url+"/api/v1/sessions", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":%q,"tenant":%q}`, email, password, tenant)))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, body, response.Cookies()
}

type sentRun struct {
	commit      string
	branch      string
	findings    *int
	covered     *int
	tests       string
	coverageGap string
	absolute    bool
}

func some(value int) *int {
	return &value
}

func (server trendsServer) post(t *testing.T, path, body string) []byte {
	t.Helper()
	status, answer := serverCall(t, http.MethodPost, server.url+"/api/v1"+path, body, nil, server.ingest)
	require.Equal(t, http.StatusCreated, status, "%s: %s", path, answer)
	return answer
}

func (server trendsServer) projectNamed(t *testing.T, key, name string) string {
	t.Helper()
	status, body := serverCall(t, http.MethodPost, server.url+"/api/v1/projects",
		fmt.Sprintf(`{"key":%q,"name":%q,"target_pattern":"//%s/..."}`, key, name, key), server.session, "")
	require.Equal(t, http.StatusCreated, status, string(body))
	status, body = serverCall(t, http.MethodGet, server.url+"/api/v1/projects/"+key, "", server.session, "")
	require.Equal(t, http.StatusOK, status, string(body))
	var found struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &found))
	require.NotEmpty(t, found.ID)
	return found.ID
}

func (server trendsServer) projectID(t *testing.T, key string) string {
	t.Helper()
	status, body := serverCall(t, http.MethodGet, server.url+"/api/v1/projects/"+key, "", server.session, "")
	require.Equal(t, http.StatusOK, status, string(body))
	var found struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &found))
	return found.ID
}

func (server trendsServer) defaultBranchOf(t *testing.T, key, branch string) {
	t.Helper()
	status, body := serverCall(t, http.MethodPut, server.url+"/api/v1/projects/"+key+"/default-branch", fmt.Sprintf(`{"default_branch":%q}`, branch), server.session, "")
	require.Equal(t, http.StatusNoContent, status, string(body))
}

func (server trendsServer) sendRuns(t *testing.T, projectID string, runs ...sentRun) {
	t.Helper()
	start, err := time.Parse(time.RFC3339, trendsClockStart)
	require.NoError(t, err)
	for _, run := range runs {
		*server.ticks++
		startedAt := start.Add(time.Duration(*server.ticks) * time.Minute).Format(time.RFC3339)
		opened := server.post(t, "/casefiles", fmt.Sprintf(`{"project_id":%q,"commit_sha":%q,"branch":%q,"started_at":%q}`, projectID, run.commit, run.branch, startedAt))
		var created struct {
			ID string `json:"case_file_id"`
		}
		require.NoError(t, json.Unmarshal(opened, &created))
		collected := startedAt
		if run.findings != nil {
			var findings []string
			for number := 0; number < *run.findings; number++ {
				findings = append(findings, fmt.Sprintf(`{"tool":"golangci-lint","rule_id":"r","severity":"warning","file_path":"a.go","line":%d,"message":"m","fingerprint":"%s-%d"}`, number+1, run.commit, number))
			}
			server.post(t, "/casefiles/"+created.ID+"/evidence", fmt.Sprintf(`{"subtype":"code_quality","source":"golangci-lint","collected_at":%q,"findings":[%s]}`, collected, strings.Join(findings, ",")))
		}
		if run.covered != nil {
			server.post(t, "/casefiles/"+created.ID+"/evidence", fmt.Sprintf(`{"subtype":"coverage","source":"bazel","collected_at":%q,"coverage":{"total_lines":100,"covered_lines":%d}}`, collected, *run.covered))
		}
		server.post(t, "/casefiles/"+created.ID+"/evidence", fmt.Sprintf(`{"subtype":"tool_execution","source":"bazel","collected_at":%q,"tool_execution":{"failures":[]}}`, collected))
		tests := run.tests
		if tests == "" {
			tests = "passed"
		}
		finalize := fmt.Sprintf(`{"tests":%q`, tests)
		if run.coverageGap != "" {
			finalize += fmt.Sprintf(`,"coverage_gap":%q`, run.coverageGap)
		}
		status, answer := serverCall(t, http.MethodPost, server.url+"/api/v1/casefiles/"+created.ID+"/finalize", finalize+"}", nil, server.ingest)
		require.Equal(t, http.StatusOK, status, string(answer))
	}
}

const (
	trendsGateOfNothing = `{"rules":[]}`
	trendsGateOpen      = `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":100000,"max_warning":100000,"max_note":100000}}}]}`
	trendsGateOfFive    = `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":100000,"max_warning":5,"max_note":100000}}}]}`
)

func (server trendsServer) gate(t *testing.T, key, body string) {
	t.Helper()
	status, answer := serverCall(t, http.MethodPut, server.url+"/api/v1/projects/"+key+"/quality-gate", body, server.session, "")
	require.Equal(t, http.StatusNoContent, status, string(answer))
}

func (server trendsServer) listedRuns(t *testing.T, key string) []map[string]any {
	t.Helper()
	status, body := serverCall(t, http.MethodGet, server.url+"/api/v1/projects/"+key+"/casefiles?limit=200", "", server.session, "")
	require.Equal(t, http.StatusOK, status, string(body))
	var list struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &list))
	return list.Items
}

type trendsRun struct {
	CommitSHA        string   `json:"commit_sha"`
	Branch           string   `json:"branch"`
	Coverage         *float64 `json:"coverage_percent"`
	TotalFindings    *int     `json:"total_findings"`
	NewFindings      int      `json:"new_findings"`
	ResolvedFindings int      `json:"resolved_findings"`
	VerdictOutcome   string   `json:"verdict_outcome"`
	Approved         bool     `json:"approved"`
	JudgedByGate     bool     `json:"judged_by_gate"`
}

type trendsChange struct {
	Latest    float64 `json:"latest"`
	Change    float64 `json:"change"`
	Direction string  `json:"direction"`
}

type trendsAnswer struct {
	Runs    []trendsRun `json:"runs"`
	Summary struct {
		Runs        int           `json:"runs"`
		Passed      int           `json:"passed"`
		WithoutGate *int          `json:"without_gate"`
		Coverage    *trendsChange `json:"coverage"`
		Findings    *trendsChange `json:"findings"`
	} `json:"summary"`
}

func shaOf(number int) string {
	return fmt.Sprintf("%07x", number) + strings.Repeat("0", 33)
}

func shortShaOf(number int) string {
	return shaOf(number)[:7]
}

func (server trendsServer) viewing(token string, args ...string) []string {
	return append([]string{"trends", "--server=" + server.url, "--token=" + token}, args...)
}

func (server trendsServer) trends(t *testing.T, project string, args ...string) gavelResult {
	t.Helper()
	return runGavelWithEnvironment(t, t.TempDir(), nil, server.viewing(server.readOnly, append([]string{"--project=" + project}, args...)...)...)
}

func (server trendsServer) trendsAnswer(t *testing.T, project string, args ...string) trendsAnswer {
	t.Helper()
	result := server.trends(t, project, append(args, "--json")...)
	require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	var answer trendsAnswer
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &answer), result.Stdout)
	return answer
}

func rowsOfTable(output string) [][]string {
	var rows [][]string
	inTable := false
	for _, line := range strings.Split(output, "\n") {
		switch {
		case strings.HasPrefix(line, "Commit"):
			inTable = true
			rows = append(rows, splitCells(line))
		case inTable && strings.TrimSpace(line) == "":
			return rows
		case inTable && !strings.HasPrefix(line, "---"):
			rows = append(rows, splitCells(line))
		}
	}
	return rows
}

func splitCells(line string) []string {
	var cells []string
	for _, cell := range strings.Split(line, "|") {
		cells = append(cells, strings.TrimSpace(cell))
	}
	return cells
}

func commitsOf(runs []trendsRun) []string {
	commits := make([]string, 0, len(runs))
	for _, run := range runs {
		commits = append(commits, run.CommitSHA)
	}
	return commits
}

func shas(numbers ...int) []string {
	listed := make([]string, 0, len(numbers))
	for _, number := range numbers {
		listed = append(listed, shaOf(number))
	}
	return listed
}

func numbersFrom(first, last int) []int {
	var numbers []int
	for number := first; number <= last; number++ {
		numbers = append(numbers, number)
	}
	return numbers
}

func plainRuns(branch string, numbers ...int) []sentRun {
	runs := make([]sentRun, 0, len(numbers))
	for _, number := range numbers {
		runs = append(runs, sentRun{commit: shaOf(number), branch: branch})
	}
	return runs
}

func workspaceDeclaring(t *testing.T, serverURL, token, project string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".gavel"), 0o755))
	declaration := fmt.Sprintf("name: trends-promises\nserver:\n  url: %s\n  token: %s\nprojects:\n  - name: %s\n    pattern: //clean/...\n    tooling:\n      go: [golangci-lint]\n", serverURL, token, project)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "MODULE.bazel"), []byte("module(name = \"trends-promises\")\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gavel", "gavel.yaml"), []byte(declaration), 0o644))
	return dir
}

type recordedHeaders struct {
	server *httptest.Server
	seen   chan string
}

func listeningForTokens(t *testing.T) *recordedHeaders {
	t.Helper()
	recorded := &recordedHeaders{seen: make(chan string, 100)}
	recorded.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		recorded.seen <- request.Header.Get("Authorization")
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"items":[]}`))
	}))
	t.Cleanup(recorded.server.Close)
	return recorded
}

func (recorded *recordedHeaders) authorizations() []string {
	var all []string
	for {
		select {
		case header := <-recorded.seen:
			all = append(all, header)
		default:
			return all
		}
	}
}

func TestTrendsPromises(t *testing.T) {
	server := startTrendsServer(t)
	count := 0
	newProject := func(t *testing.T, runs ...sentRun) string {
		t.Helper()
		count++
		key := "trk" + strconv.Itoa(count)
		server.sendRuns(t, server.projectNamed(t, key, key), runs...)
		return key
	}

	projectWithGate := func(t *testing.T, gate string, runs ...sentRun) string {
		t.Helper()
		count++
		key := "trk" + strconv.Itoa(count)
		projectID := server.projectNamed(t, key, key)
		server.gate(t, key, gate)
		server.sendRuns(t, projectID, runs...)
		return key
	}

	column := func(t *testing.T, header []string, name string) int {
		t.Helper()
		for position, cell := range header {
			if cell == name {
				return position
			}
		}
		t.Fatalf("no column %q in %v", name, header)
		return -1
	}
	rowOf := func(t *testing.T, rows [][]string, commit string) []string {
		t.Helper()
		require.NotEmpty(t, rows)
		for _, row := range rows[1:] {
			if row[0] == commit {
				return row
			}
		}
		t.Fatalf("no row for %s in %v", commit, rows)
		return nil
	}
	succeeded := func(t *testing.T, result gavelResult) gavelResult {
		t.Helper()
		require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
		return result
	}
	refused := func(t *testing.T, result gavelResult) string {
		t.Helper()
		require.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
		assert.NotContains(t, result.Stdout, "Commit")
		return result.Stdout + result.Stderr
	}

	t.Run("trends-01 a run where nobody looked for findings is shown as not measured and never as 0", func(t *testing.T) {
		key := newProject(t,
			sentRun{commit: shaOf(1), branch: "main", covered: some(80)},
			sentRun{commit: shaOf(2), branch: "main", findings: some(0), covered: some(80)})

		answer := server.trendsAnswer(t, key)
		rows := rowsOfTable(succeeded(t, server.trends(t, key)).Stdout)

		require.Equal(t, shas(2, 1), commitsOf(answer.Runs))
		assert.Nil(t, answer.Runs[1].TotalFindings)
		require.NotNil(t, answer.Runs[0].TotalFindings)
		assert.Equal(t, 0, *answer.Runs[0].TotalFindings)
		findings := column(t, rows[0], "Findings")
		assert.Equal(t, "—", rowOf(t, rows, shortShaOf(1))[findings])
		assert.Equal(t, "0", rowOf(t, rows, shortShaOf(2))[findings])
	})

	t.Run("trends-02 a run that no quality gate judged is not shown as a plain pass", func(t *testing.T) {
		count++
		key := "trk" + strconv.Itoa(count)
		projectID := server.projectNamed(t, key, key)
		server.gate(t, key, trendsGateOfNothing)
		server.sendRuns(t, projectID, sentRun{commit: shaOf(1), branch: "main", findings: some(3)})
		server.gate(t, key, trendsGateOfFive)
		server.sendRuns(t, projectID,
			sentRun{commit: shaOf(2), branch: "main", findings: some(2)},
			sentRun{commit: shaOf(3), branch: "main", findings: some(8)})

		text := succeeded(t, server.trends(t, key)).Stdout
		answer := server.trendsAnswer(t, key)
		rows := rowsOfTable(text)

		require.Len(t, rows, 4)
		verdict := column(t, rows[0], "Verdict")
		assert.Equal(t, "fail", rowOf(t, rows, shortShaOf(3))[verdict])
		assert.Equal(t, "pass", rowOf(t, rows, shortShaOf(2))[verdict])
		assert.Equal(t, "no gate", rowOf(t, rows, shortShaOf(1))[verdict])
		assert.Contains(t, text, "Pass rate: 1/2 (1 run was not judged by a quality gate)\n")
		assert.Contains(t, text, "No quality gate judged the run of "+shortShaOf(1)+": nothing was demanded of it.\n")
		assert.NotContains(t, text, "No quality gate is set for", "the project has a gate now: the note speaks of the run")
		assert.NotContains(t, text, shortShaOf(2)+": nothing was demanded")
		require.Len(t, answer.Runs, 3)
		byCommit := map[string]trendsRun{}
		for _, run := range answer.Runs {
			byCommit[run.CommitSHA] = run
		}
		assert.Equal(t, "pass", byCommit[shaOf(1)].VerdictOutcome)
		assert.True(t, byCommit[shaOf(1)].Approved)
		assert.False(t, byCommit[shaOf(1)].JudgedByGate)
		assert.True(t, byCommit[shaOf(2)].JudgedByGate)
		assert.True(t, byCommit[shaOf(3)].JudgedByGate)
		assert.Equal(t, 3, answer.Summary.Runs)
		assert.Equal(t, 1, answer.Summary.Passed)
		require.NotNil(t, answer.Summary.WithoutGate)
		assert.Equal(t, 1, *answer.Summary.WithoutGate)

		control := projectWithGate(t, trendsGateOfFive,
			sentRun{commit: shaOf(1), branch: "main", findings: some(2)},
			sentRun{commit: shaOf(2), branch: "main", findings: some(8)})
		judged := succeeded(t, server.trends(t, control)).Stdout
		judgedAnswer := server.trendsAnswer(t, control)
		assert.Contains(t, judged, "Pass rate: 1/2\n")
		assert.NotContains(t, judged, "not judged")
		assert.NotContains(t, judged, "No quality gate")
		assert.NotContains(t, judged, "no gate")
		require.NotNil(t, judgedAnswer.Summary.WithoutGate)
		assert.Equal(t, 0, *judgedAnswer.Summary.WithoutGate)
		assert.Equal(t, 1, judgedAnswer.Summary.Passed)
	})

	t.Run("trends-02 a history where no run was judged by a quality gate has no pass rate", func(t *testing.T) {
		key := newProject(t,
			sentRun{commit: shaOf(1), branch: "main", findings: some(1)},
			sentRun{commit: shaOf(2), branch: "main", findings: some(1)},
			sentRun{commit: shaOf(3), branch: "main", findings: some(1), tests: "failed", coverageGap: "tests_failed"})

		text := succeeded(t, server.trends(t, key)).Stdout
		answer := server.trendsAnswer(t, key)
		rows := rowsOfTable(text)

		verdict := column(t, rows[0], "Verdict")
		assert.Equal(t, "fail", rowOf(t, rows, shortShaOf(3))[verdict], "a run that failed without a gate still says fail")
		assert.Equal(t, "no gate", rowOf(t, rows, shortShaOf(2))[verdict])
		assert.Equal(t, "no gate", rowOf(t, rows, shortShaOf(1))[verdict])
		assert.Contains(t, text, "Pass rate: no run was judged by a quality gate\n")
		assert.NotContains(t, text, "Pass rate: 0/")
		assert.Contains(t, text, "No quality gate judged the runs of "+shortShaOf(3)+", "+shortShaOf(2)+", "+shortShaOf(1)+": nothing was demanded of them.\n")
		assert.Equal(t, 0, answer.Summary.Passed)
		require.NotNil(t, answer.Summary.WithoutGate)
		assert.Equal(t, 3, *answer.Summary.WithoutGate)
	})

	t.Run("trends-02 the note names at most three runs and counts the rest", func(t *testing.T) {
		key := newProject(t, plainRuns("main", 1, 2, 3, 4, 5)...)

		text := succeeded(t, server.trends(t, key)).Stdout

		assert.Contains(t, text, "No quality gate judged the runs of "+shortShaOf(5)+", "+shortShaOf(4)+", "+shortShaOf(3)+" and 2 more: nothing was demanded of them.\n")
		assert.Contains(t, text, "Pass rate: no run was judged by a quality gate\n")
	})

	t.Run("trends-03 without --branch only the runs of the default branch of the project are shown", func(t *testing.T) {
		key := newProject(t,
			sentRun{commit: shaOf(1), branch: "main", findings: some(0)},
			sentRun{commit: shaOf(2), branch: "feature", findings: some(0), tests: "failed", coverageGap: "tests_failed"})
		onTheServer := server.listedRuns(t, key)
		require.Len(t, onTheServer, 2)
		outcomes := map[string]any{}
		for _, run := range onTheServer {
			outcomes[run["branch"].(string)] = run["verdict_outcome"]
		}
		require.Equal(t, map[string]any{"main": "pass", "feature": "fail"}, outcomes)

		defaultBranch := server.trendsAnswer(t, key)
		everyBranch := server.trendsAnswer(t, key, "--all-branches")

		assert.Equal(t, shas(1), commitsOf(defaultBranch.Runs))
		assert.ElementsMatch(t, shas(1, 2), commitsOf(everyBranch.Runs))
	})

	t.Run("trends-04 a run made with --absolute is not shown", func(t *testing.T) {
		workspace := usableWorkspace(t)
		server.hasProject(t, "trkabs", serverGateRefusingErrs)
		config := declared(t, "trends04", declaration(gatedProject("trkabs", "//clean:clean", "go: [golangci-lint]", openFindingsGate)))
		judge := func(commit string, extra ...string) {
			args := append([]string{"judge", "--config=" + config, "--commit=" + commit, "--branch=main"}, extra...)
			result := runGavelInDir(t, workspace, append(args, server.flags()...)...)
			require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
		}

		judge(shaOf(1))
		judge(shaOf(2), "--absolute")

		onTheServer := server.listedRuns(t, "trkabs")
		require.Len(t, onTheServer, 2)
		absolute := map[string]any{}
		for _, run := range onTheServer {
			absolute[run["commit_sha"].(string)] = run["absolute"]
		}
		require.Equal(t, map[string]any{shaOf(1): false, shaOf(2): true}, absolute)
		assert.Equal(t, shas(1), commitsOf(server.trendsAnswer(t, "trkabs").Runs))
	})

	t.Run("trends-05 and trends-06 a token without the read scope shows no run and the error names the scope", func(t *testing.T) {
		key := newProject(t, sentRun{commit: shaOf(1), branch: "main", findings: some(0)})
		reading := runGavelWithEnvironment(t, t.TempDir(), nil, server.viewing(server.readOnly, "--project="+key)...)
		require.Contains(t, succeeded(t, reading).Stdout, shortShaOf(1))

		withoutRead := runGavelWithEnvironment(t, t.TempDir(), nil, server.viewing(server.ingestOnly, "--project="+key)...)

		message := refused(t, withoutRead)
		assert.Contains(t, message, "it needs the read or admin scope")
		assert.NotContains(t, message, shortShaOf(1))
	})

	t.Run("trends-07 a person of another organization cannot see the runs of the project", func(t *testing.T) {
		key := newProject(t, sentRun{commit: shaOf(1), branch: "main", findings: some(0)})
		seen := runGavelWithEnvironment(t, t.TempDir(), nil, server.viewing(server.readOnly, "--project="+key)...)
		require.Contains(t, succeeded(t, seen).Stdout, shortShaOf(1))
		missing := refused(t, runGavelWithEnvironment(t, t.TempDir(), nil, server.viewing(server.otherRead, "--project=nothere")...))

		for _, extra := range [][]string{nil, {"--all-branches"}} {
			outsider := refused(t, runGavelWithEnvironment(t, t.TempDir(), nil, server.viewing(server.otherRead, append([]string{"--project=" + key}, extra...)...)...))
			absent := refused(t, runGavelWithEnvironment(t, t.TempDir(), nil, server.viewing(server.otherRead, append([]string{"--project=nothere"}, extra...)...)...))

			assert.Contains(t, outsider, "status 404", extra)
			assert.Equal(t, strings.ReplaceAll(absent, "nothere", "PROJECT"), strings.ReplaceAll(outsider, key, "PROJECT"), extra)
			assert.NotContains(t, outsider, shortShaOf(1), extra)
		}
		assert.Contains(t, missing, "status 404: the server does not know the project")
	})

	t.Run("trends-08 the token of gavel.yaml is never sent to a server that is not the one of that file", func(t *testing.T) {
		key := newProject(t, sentRun{commit: shaOf(1), branch: "main", findings: some(0)})
		own := runGavelWithEnvironment(t, workspaceDeclaring(t, server.url, server.readOnly, key), nil, "trends", "--project="+key)
		require.Contains(t, succeeded(t, own).Stdout, shortShaOf(1))
		listening := listeningForTokens(t)
		toTheFile := runGavelWithEnvironment(t, workspaceDeclaring(t, listening.server.URL, server.readOnly, key), nil, "trends", "--project="+key)
		require.Equal(t, 1, toTheFile.ExitCode)
		require.Equal(t, []string{"Bearer " + server.readOnly}, listening.authorizations()[:1], "the token does travel to the server of the file")
		listening.authorizations()

		dir := workspaceDeclaring(t, server.url, server.readOnly, key)
		byOption := runGavelWithEnvironment(t, dir, nil, "trends", "--project="+key, "--server="+listening.server.URL)
		byVariable := runGavelWithEnvironment(t, dir, []string{"GAVEL_SERVER_URL=" + listening.server.URL}, "trends", "--project="+key)

		assert.Equal(t, 1, byOption.ExitCode)
		assert.Equal(t, 1, byVariable.ExitCode)
		arrived := listening.authorizations()
		require.NotEmpty(t, arrived, "the requests did reach the other server")
		for _, header := range arrived {
			assert.Empty(t, header)
		}
	})

	t.Run("trends-09 the help never prints the token", func(t *testing.T) {
		key := newProject(t, sentRun{commit: shaOf(1), branch: "main", findings: some(0)})
		viaVariable := runGavelWithEnvironment(t, t.TempDir(), []string{"GAVEL_TOKEN=" + server.readOnly}, "trends", "--project="+key, "--server="+server.url)
		require.Contains(t, succeeded(t, viaVariable).Stdout, shortShaOf(1), "the command does read the token of the environment")

		for _, token := range []string{"secret123", server.readOnly} {
			help := runGavelWithEnvironment(t, t.TempDir(), []string{"GAVEL_TOKEN=" + token}, "trends", "--help")
			assert.Equal(t, 0, help.ExitCode)
			assert.Contains(t, help.Stdout, "--token")
			assert.NotContains(t, help.Stdout+help.Stderr, token)
		}
		flagged := runGavelWithEnvironment(t, t.TempDir(), nil, "trends", "--token=secret123", "--help")
		assert.NotContains(t, flagged.Stdout+flagged.Stderr, "secret123")
	})

	t.Run("trends-10 when the server does not answer the exit code is 1 and no table is printed", func(t *testing.T) {
		key := newProject(t, sentRun{commit: shaOf(1), branch: "main", findings: some(0)})
		require.Contains(t, succeeded(t, server.trends(t, key)).Stdout, shortShaOf(1))

		down := runGavelWithEnvironment(t, t.TempDir(), nil, "trends", "--project="+key, "--server=http://"+freeAddress(t), "--token="+server.readOnly)

		assert.Contains(t, refused(t, down), "could not reach Gavel server")
	})

	t.Run("trends-11 with no server configured the exit code is 1 and it says how to give one", func(t *testing.T) {
		key := newProject(t, sentRun{commit: shaOf(1), branch: "main", findings: some(0)})

		without := runGavelWithEnvironment(t, t.TempDir(), nil, "trends", "--project="+key)

		assert.Contains(t, refused(t, without), "trends require a Gavel server: set server.url in gavel.yaml, GAVEL_SERVER_URL or --server")
		given := runGavelWithEnvironment(t, t.TempDir(), nil, "trends", "--project="+key, "--server="+server.url, "--token="+server.readOnly)
		assert.Contains(t, succeeded(t, given).Stdout, shortShaOf(1))
	})

	t.Run("trends-30 when the token is not accepted the error says how to give another one", func(t *testing.T) {
		key := newProject(t, sentRun{commit: shaOf(1), branch: "main", findings: some(0)})
		require.Contains(t, succeeded(t, server.trends(t, key)).Stdout, shortShaOf(1))

		run := runGavelWithEnvironment(t, t.TempDir(), nil, "trends", "--project="+key, "--server="+server.url, "--token=bad")

		said := refused(t, run)
		assert.Contains(t, said, "401")
		assert.Contains(t, said, "GAVEL_TOKEN")
		assert.Contains(t, said, "--token")
	})

	t.Run("trends-12 when the server does not have the project the exit code is 1 and it is not an empty history", func(t *testing.T) {
		server.projectNamed(t, "trkempty", "trkempty")
		empty := succeeded(t, server.trends(t, "trkempty"))
		require.Contains(t, empty.Stdout, "No analysis history found for project trkempty")

		missing := refused(t, server.trends(t, "nothere"))

		assert.Contains(t, missing, "the server does not know the project")
		assert.NotContains(t, missing, "No analysis history")
	})

	t.Run("trends-13 it shows the coverage, the findings and the verdict of each run as the server has them", func(t *testing.T) {
		key := projectWithGate(t, trendsGateOpen,
			sentRun{commit: shaOf(1), branch: "main", findings: some(10), covered: some(80)},
			sentRun{commit: shaOf(2), branch: "main", findings: some(4), covered: some(70)},
			sentRun{commit: shaOf(3), branch: "main", findings: some(7), covered: some(55), tests: "failed", coverageGap: "tests_failed"})
		onTheServer := map[string]map[string]any{}
		for _, run := range server.listedRuns(t, key) {
			onTheServer[run["commit_sha"].(string)] = run
		}
		require.Len(t, onTheServer, 3)

		answer := server.trendsAnswer(t, key)
		rows := rowsOfTable(succeeded(t, server.trends(t, key)).Stdout)

		require.Equal(t, shas(3, 2, 1), commitsOf(answer.Runs))
		require.Len(t, rows, 4)
		verdicts := map[string]string{}
		for _, run := range answer.Runs {
			stored := onTheServer[run.CommitSHA]
			assert.Equal(t, stored["total_findings"], float64(*run.TotalFindings), run.CommitSHA)
			assert.Equal(t, stored["new_findings"], float64(run.NewFindings), run.CommitSHA)
			assert.Equal(t, stored["resolved_findings"], float64(run.ResolvedFindings), run.CommitSHA)
			assert.Equal(t, stored["verdict_outcome"], run.VerdictOutcome, run.CommitSHA)
			if stored["coverage_percent"] == nil {
				assert.Nil(t, run.Coverage, run.CommitSHA)
			} else {
				require.NotNil(t, run.Coverage, run.CommitSHA)
				assert.Equal(t, stored["coverage_percent"], *run.Coverage, run.CommitSHA)
			}
			row := rowOf(t, rows, run.CommitSHA[:7])
			assert.Equal(t, strconv.Itoa(*run.TotalFindings), row[column(t, rows[0], "Findings")])
			assert.Equal(t, strconv.Itoa(run.NewFindings), row[column(t, rows[0], "New")])
			assert.Equal(t, strconv.Itoa(run.ResolvedFindings), row[column(t, rows[0], "Fixed")])
			verdicts[run.CommitSHA] = row[column(t, rows[0], "Verdict")]
		}
		assert.Equal(t, map[string]string{shaOf(1): "pass", shaOf(2): "pass", shaOf(3): "fail"}, verdicts)
		assert.Equal(t, "70.0%", rowOf(t, rows, shortShaOf(2))[column(t, rows[0], "Coverage")])
	})

	t.Run("trends-14 and trends-15 the newest commit is first and judging an old commit again does not move it up", func(t *testing.T) {
		key := newProject(t, plainRuns("main", 1, 2, 3)...)
		assert.Equal(t, shas(3, 2, 1), commitsOf(server.trendsAnswer(t, key).Runs))

		runOf := func(commit string) string {
			for _, run := range server.listedRuns(t, key) {
				if run["commit_sha"] == commit {
					return run["id"].(string)
				}
			}
			return ""
		}
		before := runOf(shaOf(1))
		require.NotEmpty(t, before)

		server.sendRuns(t, server.projectID(t, key), plainRuns("main", 1)...)

		again := server.trendsAnswer(t, key)
		require.NotEqual(t, before, runOf(shaOf(1)), "the old commit was judged again: it is a new run")
		require.NotEmpty(t, again.Runs)
		assert.Equal(t, shaOf(3), again.Runs[0].CommitSHA)
	})

	t.Run("trends-16 and trends-17 --branch shows only that branch and --all-branches says the branch of each run", func(t *testing.T) {
		key := newProject(t, plainRuns("main", 1, 2, 3)...)
		server.sendRuns(t, server.projectID(t, key), plainRuns("release", numbersFrom(11, 32)...)...)

		release := server.trendsAnswer(t, key, "--branch=release", "--limit=20")
		every := server.trends(t, key, "--all-branches", "--limit=30")
		rows := rowsOfTable(succeeded(t, every).Stdout)

		assert.Equal(t, shas(numbersFrom(13, 32)...), reversed(commitsOf(release.Runs)))
		for _, run := range release.Runs {
			assert.Equal(t, "release", run.Branch)
		}
		branches := map[string]int{}
		for _, row := range rows[1:] {
			branches[row[column(t, rows[0], "Branch")]]++
		}
		assert.Equal(t, map[string]int{"main": 3, "release": 22}, branches)
	})

	t.Run("trends-18 and trends-19 --branch with --all-branches, or given empty, is refused", func(t *testing.T) {
		key := newProject(t, plainRuns("main", 1)...)
		require.Contains(t, succeeded(t, server.trends(t, key, "--branch=main")).Stdout, shortShaOf(1))
		require.Contains(t, succeeded(t, server.trends(t, key, "--all-branches")).Stdout, shortShaOf(1))

		both := refused(t, server.trends(t, key, "--branch=main", "--all-branches"))
		empty := refused(t, server.trends(t, key, "--branch="))
		emptyAsWord := refused(t, runGavelWithEnvironment(t, t.TempDir(), nil, server.viewing(server.readOnly, "--project="+key, "--branch", "")...))

		assert.Contains(t, both, "--branch and --all-branches cannot be used together")
		assert.Contains(t, empty, givenEmpty("branch"))
		assert.Contains(t, emptyAsWord, givenEmpty("branch"))
	})

	t.Run("trends-20 the heading names the branch that is shown", func(t *testing.T) {
		key := newProject(t, plainRuns("main", 1)...)
		require.Contains(t, succeeded(t, server.trends(t, key)).Stdout, "branch: main)")
		server.defaultBranchOf(t, key, "develop")
		server.sendRuns(t, server.projectID(t, key), plainRuns("develop", 2)...)

		result := succeeded(t, server.trends(t, key))

		assert.Contains(t, result.Stdout, fmt.Sprintf("# Trends — %s (last 1 runs, branch: develop)", key))
		assert.Equal(t, shas(2), commitsOf(server.trendsAnswer(t, key).Runs))
	})

	t.Run("trends-21 and trends-22 without --limit it shows the last 10 runs and --limit below 1 is refused", func(t *testing.T) {
		key := newProject(t, plainRuns("main", numbersFrom(1, 15)...)...)

		rows := rowsOfTable(succeeded(t, server.trends(t, key)).Stdout)
		wider := server.trendsAnswer(t, key, "--limit=15")

		require.Len(t, rows, 11)
		assert.Equal(t, shortShaOf(15), rows[1][0])
		assert.Equal(t, shortShaOf(6), rows[10][0])
		assert.Len(t, wider.Runs, 15)
		for _, limit := range []string{"--limit=0", "--limit=-5"} {
			assert.Contains(t, refused(t, server.trends(t, key, limit)), "limit must be at least 1", limit)
		}
		assert.Len(t, server.trendsAnswer(t, key, "--limit=1").Runs, 1)
	})

	t.Run("trends-23 --limit above 200 shows as many runs as were asked", func(t *testing.T) {
		key := newProject(t, plainRuns("main", numbersFrom(1, 232)...)...)

		answer := server.trendsAnswer(t, key, "--limit=230")

		require.Len(t, answer.Runs, 230)
		assert.Equal(t, shaOf(232), answer.Runs[0].CommitSHA)
		assert.Equal(t, shaOf(3), answer.Runs[229].CommitSHA)
	})

	t.Run("trends-24 and trends-25 a fall of the coverage is worsening and a fall of the findings is improving", func(t *testing.T) {
		falling := newProject(t,
			sentRun{commit: shaOf(1), branch: "main", findings: some(10), covered: some(80)},
			sentRun{commit: shaOf(2), branch: "main", findings: some(7), covered: some(75)},
			sentRun{commit: shaOf(3), branch: "main", findings: some(4), covered: some(70)})
		rising := newProject(t,
			sentRun{commit: shaOf(1), branch: "main", findings: some(4), covered: some(60)},
			sentRun{commit: shaOf(2), branch: "main", findings: some(10), covered: some(80)})

		fall := server.trendsAnswer(t, falling)
		text := succeeded(t, server.trends(t, falling)).Stdout
		rise := server.trendsAnswer(t, rising)

		require.NotNil(t, fall.Summary.Coverage)
		assert.Equal(t, trendsChange{Latest: 70, Change: -10, Direction: "worsening"}, *fall.Summary.Coverage)
		require.NotNil(t, fall.Summary.Findings)
		assert.Equal(t, trendsChange{Latest: 4, Change: -6, Direction: "improving"}, *fall.Summary.Findings)
		assert.Contains(t, text, "Coverage: 70.0% (↓ -10.0% over 3 runs, worsening)")
		assert.Contains(t, text, "Findings: 4 (↓ -6 over 3 runs, improving)")
		require.NotNil(t, rise.Summary.Coverage)
		assert.Equal(t, "improving", rise.Summary.Coverage.Direction)
		require.NotNil(t, rise.Summary.Findings)
		assert.Equal(t, "worsening", rise.Summary.Findings.Direction)
	})

	t.Run("trends-26 when the coverage was not measured in the first or the last run there is no change of coverage", func(t *testing.T) {
		measured := newProject(t,
			sentRun{commit: shaOf(1), branch: "main", findings: some(1), covered: some(80)},
			sentRun{commit: shaOf(2), branch: "main", findings: some(1), covered: some(70)})
		require.NotNil(t, server.trendsAnswer(t, measured).Summary.Coverage)
		lastUnmeasured := newProject(t,
			sentRun{commit: shaOf(1), branch: "main", findings: some(1), covered: some(80)},
			sentRun{commit: shaOf(2), branch: "main", findings: some(1), tests: "failed", coverageGap: "tests_failed"})
		firstUnmeasured := newProject(t,
			sentRun{commit: shaOf(1), branch: "main", findings: some(1), tests: "failed", coverageGap: "tests_failed"},
			sentRun{commit: shaOf(2), branch: "main", findings: some(1), covered: some(70)})

		for name, key := range map[string]string{"last": lastUnmeasured, "first": firstUnmeasured} {
			answer := server.trendsAnswer(t, key)
			text := succeeded(t, server.trends(t, key)).Stdout

			require.Len(t, answer.Runs, 2, name)
			assert.Nil(t, answer.Summary.Coverage, name)
			assert.NotContains(t, text, "Coverage:", name)
		}
		last := rowsOfTable(succeeded(t, server.trends(t, lastUnmeasured)).Stdout)
		assert.Equal(t, "—", rowOf(t, last, shortShaOf(2))[column(t, last[0], "Coverage")])
		first := rowsOfTable(succeeded(t, server.trends(t, firstUnmeasured)).Stdout)
		assert.Equal(t, "—", rowOf(t, first, shortShaOf(1))[column(t, first[0], "Coverage")])
	})

	t.Run("trends-27 with --json the answer is an object that has the runs in runs", func(t *testing.T) {
		key := newProject(t, plainRuns("main", 1, 2, 3)...)

		result := succeeded(t, server.trends(t, key, "--json"))

		var object map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &object), result.Stdout)
		var runs []json.RawMessage
		require.NoError(t, json.Unmarshal(object["runs"], &runs))
		assert.Len(t, runs, 3)
	})

	t.Run("trends-28 --project accepts the name that gavel.yaml gives the project and its key", func(t *testing.T) {
		server.sendRuns(t, server.projectNamed(t, "my-project", "My Project"), sentRun{commit: shaOf(1), branch: "main", findings: some(1)}, sentRun{commit: shaOf(2), branch: "main", findings: some(2)})
		dir := workspaceDeclaring(t, server.url, server.readOnly, "My Project")

		byName := succeeded(t, runGavelWithEnvironment(t, dir, nil, "trends", "--project=My Project", "--json"))
		byKey := succeeded(t, runGavelWithEnvironment(t, dir, nil, "trends", "--project=my-project", "--json"))

		var answer trendsAnswer
		require.NoError(t, json.Unmarshal([]byte(byName.Stdout), &answer))
		assert.Equal(t, shas(2, 1), commitsOf(answer.Runs))
		assert.Equal(t, byKey.Stdout, byName.Stdout)
	})

	t.Run("trends-29 it works outside a workspace when the key and the server are given", func(t *testing.T) {
		key := newProject(t, plainRuns("main", 1, 2)...)
		empty := t.TempDir()
		entries, err := os.ReadDir(empty)
		require.NoError(t, err)
		require.Empty(t, entries)

		result := succeeded(t, runGavelWithEnvironment(t, empty, nil, "trends", "--project="+key, "--server="+server.url, "--token="+server.readOnly))

		rows := rowsOfTable(result.Stdout)
		require.Len(t, rows, 3)
		assert.Equal(t, shortShaOf(2), rows[1][0])
		assert.Equal(t, shortShaOf(1), rows[2][0])
	})
}

func reversed(values []string) []string {
	flipped := make([]string, len(values))
	for position, value := range values {
		flipped[len(values)-1-position] = value
	}
	return flipped
}
