//go:build e2e

package mcp_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/internal/e2ebazel"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

const (
	promiseCallLimit    = 5 * time.Minute
	promiseCommandLimit = 5 * time.Minute

	promiseCleanSource = `// Package alpha has nothing to report.
package alpha

// Add returns the sum of a and b.
func Add(a, b int) int { return a + b }
`

	promiseSourceWithOneError = `// Package alpha has one unchecked error.
package alpha

import "os"

// Add removes a file and returns the sum of a and b.
func Add(a, b int) int {
	os.Remove("x")
	return a + b
}
`
)

var (
	promiseBazelRuns = e2ebazel.New(e2ebazel.DefaultLimit)
	promiseDiskCache *e2ebazel.DiskCache

	promiseSceneOnce sync.Once
	promiseSceneDir  string
	promiseSceneErr  error
)

func TestMain(m *testing.M) {
	os.Exit(runPromiseSuite(m))
}

func runPromiseSuite(m *testing.M) int {
	cache, err := e2ebazel.NewDiskCache()
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		return 1
	}
	promiseDiskCache = cache
	code := m.Run()
	if promiseSceneDir != "" {
		if err := promiseBazelRuns.Expunge(promiseSceneDir, promiseSceneDir); err != nil {
			fmt.Fprintln(os.Stderr, "FAIL:", err)
			code = 1
		}
		if err := os.RemoveAll(promiseSceneDir); err != nil {
			fmt.Fprintln(os.Stderr, "FAIL: remove the scene:", err)
			code = 1
		}
	}
	if err := cache.Remove(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		code = 1
	}
	return code
}

func promiseProjectRoot(t *testing.T) string {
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
		require.NotEqual(t, dir, parent, "no MODULE.bazel found walking up from the working directory")
		dir = parent
	}
}

func promiseGavelBinary(t *testing.T) string {
	t.Helper()
	if binary := os.Getenv("GAVEL_BINARY"); binary != "" {
		if _, err := os.Stat(binary); err == nil {
			return binary
		}
		t.Skipf("GAVEL_BINARY set to %s but file not found", binary)
	}
	root := promiseProjectRoot(t)
	cmd := exec.Command("bazel", "cquery", "//apps/cli/cmd/gavel", "--output=files")
	cmd.Dir = root
	output, err := cmd.Output()
	if err == nil {
		binary := filepath.Join(root, strings.TrimSpace(string(output)))
		if _, err := os.Stat(binary); err == nil {
			return binary
		}
	}
	t.Skip("gavel binary not found, run: bazel build //apps/cli/cmd/gavel")
	return ""
}

func promiseServerBinary(t *testing.T) string {
	t.Helper()
	if binary := os.Getenv("GAVEL_SERVER_BINARY"); binary != "" {
		if _, err := os.Stat(binary); err == nil {
			return binary
		}
		t.Skipf("GAVEL_SERVER_BINARY set to %s but file not found", binary)
	}
	root := promiseProjectRoot(t)
	cmd := exec.Command("bazel", "cquery", "//apps/server/cmd/gavel-server", "--output=files")
	cmd.Dir = root
	output, err := cmd.Output()
	if err == nil {
		binary := filepath.Join(root, strings.TrimSpace(string(output)))
		if _, err := os.Stat(binary); err == nil {
			return binary
		}
	}
	t.Skip("gavel-server binary not found, run: bazel build //apps/server/cmd/gavel-server")
	return ""
}

func promiseEnvironment(extra ...string) []string {
	var environment []string
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GAVEL_") && !strings.HasPrefix(variable, "BUILD_WORKSPACE_DIRECTORY=") {
			environment = append(environment, variable)
		}
	}
	return append(environment, extra...)
}

func promiseBuildFile(name string) string {
	return fmt.Sprintf(`load("@rules_go//go:def.bzl", "go_library", "go_test")

go_library(
    name = %[1]q,
    srcs = ["%[1]s.go"],
    importpath = "github.com/example/go-repo/%[1]s",
    visibility = ["//visibility:public"],
)

go_test(
    name = "%[1]s_test",
    srcs = ["%[1]s_test.go"],
    embed = [":%[1]s"],
)
`, name)
}

func promiseTestSource(name string) string {
	return fmt.Sprintf(`package %s

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("1 + 2 is 3")
	}
}
`, name)
}

const promiseArchitecture = `layers:
  low: ["alpha/..."]
  high: ["beta/..."]

rules:
  - name: low-imports-nothing-high
    source: low
    deny: [high]
`

const promiseGate = `      quality_gate:
        findings:
            max_error: 0
        architecture_violations:
            max: 0
`

func promiseDeclaration(projects ...string) string {
	return "name: scene\nprojects:\n" + strings.Join(projects, "")
}

func promiseProject(name, pattern, tooling, gate string) string {
	return fmt.Sprintf("    - name: %s\n      pattern: %s\n      tooling:\n        go: [%s]\n%s", name, pattern, tooling, gate)
}

var promiseTwoProjects = promiseDeclaration(
	promiseProject("alpha", "//alpha/...", "golangci-lint, archtest", promiseGate),
	promiseProject("beta", "//beta/...", "golangci-lint, archtest", promiseGate),
)

func promiseGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=e2e@example.com", "-c", "user.name=e2e", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), output)
	return string(output)
}

func promiseCommitted(t *testing.T, dir string) func() {
	t.Helper()
	promiseGit(t, dir, "add", "-A")
	promiseGit(t, dir, "commit", "-q", "-m", "work")
	return func() { promiseGit(t, dir, "reset", "-q", "HEAD~1") }
}

func promiseWrite(t *testing.T, dir, relative, content string) {
	t.Helper()
	path := filepath.Join(dir, relative)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func promiseRead(t *testing.T, dir, relative string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, relative))
	require.NoError(t, err)
	return string(data)
}

func promiseCommand(t *testing.T, dir string, extraEnvironment []string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), promiseCommandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, promiseGavelBinary(t), args...)
	cmd.Dir = dir
	cmd.Env = promiseEnvironment(extraEnvironment...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.NoError(t, ctx.Err(), "gavel %s did not end", strings.Join(args, " "))
	if exitErr, isExit := err.(*exec.ExitError); isExit {
		return stdout.String(), stderr.String(), exitErr.ExitCode()
	}
	require.NoError(t, err)
	return stdout.String(), stderr.String(), 0
}

func promiseScene(t *testing.T) string {
	t.Helper()
	promiseSceneOnce.Do(func() { promiseSceneDir, promiseSceneErr = buildPromiseScene(t) })
	require.NoError(t, promiseSceneErr)
	return promiseSceneDir
}

func buildPromiseScene(t *testing.T) (string, error) {
	t.Helper()
	root := promiseProjectRoot(t)
	digest := sha256.Sum256([]byte(root))
	dir, err := e2ebazel.PrivateFolder("gavel-e2e-mcp-" + hex.EncodeToString(digest[:6]))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(dir); err == nil {
		if err := promiseBazelRuns.Expunge(dir, dir); err != nil {
			return "", fmt.Errorf("what a previous run left in %s: %w", dir, err)
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	example := filepath.Join(root, "examples", "go-repo")
	for _, name := range []string{".bazelrc", ".bazelversion", ".golangci.yml", "BUILD.bazel", "MODULE.bazel", "go.mod"} {
		data, err := os.ReadFile(filepath.Join(example, name))
		if err != nil {
			return "", err
		}
		if name == ".golangci.yml" {
			data = append(data, []byte("\nissues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n")...)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return "", err
		}
	}
	if err := promiseDiskCache.Use(dir); err != nil {
		return "", err
	}
	files := map[string]string{
		".gitignore":              "bazel-*\nMODULE.bazel.lock\n",
		".gavel/gavel.yaml":       promiseTwoProjects,
		".gavel/architecture.yml": promiseArchitecture,
		"alpha/BUILD.bazel":       promiseBuildFile("alpha"),
		"alpha/alpha.go":          promiseCleanSource,
		"alpha/alpha_test.go":     promiseTestSource("alpha"),
		"beta/BUILD.bazel":        promiseBuildFile("beta"),
		"beta/beta.go":            strings.ReplaceAll(promiseCleanSource, "alpha", "beta"),
		"beta/beta_test.go":       promiseTestSource("beta"),
		"README.md":               "# scene\n",
		"loose/loose.go":          "package loose\n",
	}
	for relative, content := range files {
		path := filepath.Join(dir, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return "", err
		}
	}
	stdout, stderr, code := promiseCommand(t, dir, nil, "init", "--from=.gavel/gavel.yaml")
	if code != 0 {
		return "", fmt.Errorf("gavel init in the scene: exit %d\n%s\n%s", code, stdout, stderr)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "scene"}} {
		promiseGit(t, dir, args...)
	}
	return dir, nil
}

func promiseWorkspace(t *testing.T) string {
	t.Helper()
	dir := promiseScene(t)
	reset := func() {
		promiseGit(t, dir, "checkout", "-q", "--", ".")
		promiseGit(t, dir, "clean", "-fdq")
	}
	reset()
	t.Cleanup(reset)
	return dir
}

func promiseTree(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil || relative == "." {
			return err
		}
		if strings.HasPrefix(entry.Name(), "bazel-") || relative == "MODULE.bazel.lock" || relative == ".git" || strings.HasPrefix(relative, ".git"+string(filepath.Separator)) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			found[relative] = "-> " + target
			return err
		}
		if entry.IsDir() {
			found[relative+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found[relative] = string(data)
		return nil
	}))
	return found
}

func promiseChanged(before, after map[string]string) []string {
	var changed []string
	for path, content := range after {
		if previous, existed := before[path]; !existed || previous != content {
			changed = append(changed, path)
		}
	}
	for path := range before {
		if _, stays := after[path]; !stays {
			changed = append(changed, path)
		}
	}
	sort.Strings(changed)
	return changed
}

type promiseAnswer struct {
	Text    string
	IsError bool
}

func promiseConnect(t *testing.T, dir string, extraEnvironment []string, flags ...string) *mcpsdk.ClientSession {
	t.Helper()
	cmd := exec.Command(promiseGavelBinary(t), append([]string{"mcp"}, flags...)...)
	cmd.Dir = dir
	cmd.Env = promiseEnvironment(extraEnvironment...)
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "promises", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcpsdk.CommandTransport{Command: cmd}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func promiseCall(t *testing.T, session *mcpsdk.ClientSession, tool string, arguments map[string]any) promiseAnswer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), promiseCallLimit)
	defer cancel()
	result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: tool, Arguments: arguments})
	require.NoError(t, err)
	var text []string
	for _, content := range result.Content {
		if piece, isText := content.(*mcpsdk.TextContent); isText {
			text = append(text, piece.Text)
		}
	}
	require.NotEmpty(t, text, "%s answered nothing", tool)
	return promiseAnswer{Text: strings.Join(text, "\n"), IsError: result.IsError}
}

func promiseReadResource(t *testing.T, session *mcpsdk.ClientSession, uri string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), promiseCallLimit)
	defer cancel()
	result, err := session.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: uri})
	require.NoError(t, err)
	var text []string
	for _, content := range result.Contents {
		text = append(text, content.Text)
	}
	return strings.Join(text, "\n")
}

type promiseCalls struct {
	session *mcpsdk.ClientSession
	answers map[string]promiseAnswer
}

func promiseCallsOver(session *mcpsdk.ClientSession) *promiseCalls {
	return &promiseCalls{session: session, answers: map[string]promiseAnswer{}}
}

func (calls *promiseCalls) call(t *testing.T, tool string, arguments map[string]any) promiseAnswer {
	t.Helper()
	encoded, err := json.Marshal(arguments)
	require.NoError(t, err)
	key := tool + string(encoded)
	if answer, known := calls.answers[key]; known {
		return answer
	}
	answer := promiseCall(t, calls.session, tool, arguments)
	calls.answers[key] = answer
	return answer
}

func (calls *promiseCalls) everyAnswer() string {
	var all []string
	for _, answer := range calls.answers {
		all = append(all, answer.Text)
	}
	return strings.Join(all, "\n")
}

type promiseServer struct {
	url         string
	session     *http.Cookie
	token       string
	ingestToken string
}

const (
	promiseAdminEmail     = "admin@gavel.local"
	promiseAdminFirst     = "changeme"
	promiseAdminPassword  = "mcp-promises-password-123!"
	promiseStartLimit     = 60 * time.Second
	promisePollEvery      = 200 * time.Millisecond
	promiseRequestLimit   = 30 * time.Second
	promisePermissiveGate = `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":1000000,"max_warning":1000000,"max_note":1000000}}}]}`
)

func promiseFreeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())
	return address
}

func promiseDatabase(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	sharedDSN := testkit.TestDSN(t)
	admin, err := database.Open(ctx, sharedDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	name := testkit.OwnDatabaseName("mcppromises")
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

func promiseHTTP(t *testing.T, method, url, body string, session *http.Cookie) (int, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), promiseRequestLimit)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	if session != nil {
		request.AddCookie(session)
	}
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	var answer strings.Builder
	buffer := make([]byte, 4096)
	for {
		count, readErr := response.Body.Read(buffer)
		answer.Write(buffer[:count])
		if readErr != nil {
			break
		}
	}
	return response.StatusCode, []byte(answer.String())
}

func promiseSessionOf(t *testing.T, url, password string) *http.Cookie {
	t.Helper()
	status, _ := promiseHTTP(t, http.MethodGet, url+"/api/v1/health", "", nil)
	require.Equal(t, http.StatusOK, status)
	request, err := http.NewRequest(http.MethodPost, url+"/api/v1/sessions", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":%q}`, promiseAdminEmail, password)))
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

func promiseNewToken(t *testing.T, url string, session *http.Cookie, name string, scopes string) string {
	t.Helper()
	status, body := promiseHTTP(t, http.MethodPost, url+"/api/v1/me/tokens", fmt.Sprintf(`{"name":%q,"scopes":%s}`, name, scopes), session)
	require.Equal(t, http.StatusCreated, status, string(body))
	var created struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(body, &created))
	require.NotEmpty(t, created.Token)
	return created.Token
}

func promiseStartServer(t *testing.T) promiseServer {
	t.Helper()
	address := promiseFreeAddress(t)
	url := "http://" + address
	cmd := exec.Command(promiseServerBinary(t), "serve")
	cmd.Env = []string{
		"GAVEL_DATABASE_URL=" + promiseDatabase(t),
		"GAVEL_ADDR=" + address,
		"GAVEL_SECURE_COOKIES=false",
		"GAVEL_ADMIN_PASSWORD=" + promiseAdminFirst,
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + os.Getenv("PATH"),
	}
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	deadline := time.Now().Add(promiseStartLimit)
	for {
		response, err := http.Get(url + "/api/v1/health")
		if err == nil {
			ready := response.StatusCode == http.StatusOK
			response.Body.Close()
			if ready {
				break
			}
		}
		require.True(t, time.Now().Before(deadline), "the server was not ready within %s", promiseStartLimit)
		time.Sleep(promisePollEvery)
	}
	first := promiseSessionOf(t, url, promiseAdminFirst)
	status, body := promiseHTTP(t, http.MethodPost, url+"/api/v1/me/password",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, promiseAdminFirst, promiseAdminPassword), first)
	require.Equal(t, http.StatusNoContent, status, string(body))
	session := promiseSessionOf(t, url, promiseAdminPassword)
	server := promiseServer{url: url, session: session}
	server.token = promiseNewToken(t, url, session, "full", `["ingest","project_sync","read"]`)
	server.ingestToken = promiseNewToken(t, url, session, "ingest-only", `["ingest"]`)
	return server
}

func (server promiseServer) hasProject(t *testing.T, key, pattern, gate string) {
	t.Helper()
	status, body := promiseHTTP(t, http.MethodPost, server.url+"/api/v1/projects",
		fmt.Sprintf(`{"key":%q,"name":%q,"target_pattern":%q}`, key, key, pattern), server.session)
	require.Equal(t, http.StatusCreated, status, string(body))
	status, body = promiseHTTP(t, http.MethodPut, server.url+"/api/v1/projects/"+key+"/quality-gate", gate, server.session)
	require.Equal(t, http.StatusNoContent, status, string(body))
}

func (server promiseServer) runsOf(t *testing.T, key string) int {
	t.Helper()
	status, body := promiseHTTP(t, http.MethodGet, server.url+"/api/v1/projects/"+key+"/casefiles", "", server.session)
	require.Equal(t, http.StatusOK, status, string(body))
	var list struct {
		Items []json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &list))
	return len(list.Items)
}

func promiseManySource(count int) string {
	var source strings.Builder
	source.WriteString("// Package many has many functions without a comment.\npackage many\n")
	for number := 1; number <= count; number++ {
		source.WriteString(fmt.Sprintf("\nfunc F%d() {}\n", number))
	}
	return source.String()
}

func promiseLibraryBuild(name string) string {
	return fmt.Sprintf(`load("@rules_go//go:def.bzl", "go_library")

go_library(
    name = %[1]q,
    srcs = ["%[1]s.go"],
    importpath = "github.com/example/go-repo/alpha/%[1]s",
    visibility = ["//visibility:public"],
)
`, name)
}

const (
	promiseLocalSentence  = "Judged with the quality gate of gavel.yaml and the baseline in .gavel/baseline."
	promiseNoBaseline     = "No baseline to compare with: every finding counts as new."
	promiseServerSentence = "the ones CI uses. Nothing was sent."

	promisePartiallyTested = promiseCleanSource + "\n// Sub returns the difference of a and b.\nfunc Sub(a, b int) int {\n\treturn a - b\n}\n"

	promiseImportsHigh = `// Package alpha reaches into a layer it must not.
package alpha

import _ "github.com/example/go-repo/beta"

// Add returns the sum of a and b.
func Add(a, b int) int { return a + b }
`
)

func promiseVerdictOf(text, project string) string {
	marker := "## " + project + " \u2014 "
	start := strings.Index(text, marker)
	if start < 0 {
		return ""
	}
	rest := text[start+len(marker):]
	if end := strings.Index(rest, "\n"); end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(rest)
}

func promiseSummaryVerdicts(output string) map[string]string {
	verdicts := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[1] == "PASS" || fields[1] == "FAIL") && (fields[0] == "alpha" || fields[0] == "beta") {
			verdicts[fields[0]] = fields[1]
		}
	}
	return verdicts
}

func promiseOutsideDirectory(t *testing.T) (string, string) {
	t.Helper()
	other := filepath.Join(filepath.Dir(promiseScene(t)), "gavel-e2e-mcp-outside")
	require.NoError(t, os.RemoveAll(other))
	require.NoError(t, os.MkdirAll(other, 0o755))
	t.Cleanup(func() { _ = os.RemoveAll(other) })
	return other, "../gavel-e2e-mcp-outside/a.go"
}

const promiseStrictGate = `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":0,"max_warning":1000000,"max_note":1000000}}}]}`

func TestMCPPromisesAboutRunsThatNoQualityGateJudged(t *testing.T) {
	t.Run("trends-02 gavel_trends does not show a run that no quality gate judged as a plain pass", func(t *testing.T) {
		dir := promiseWorkspace(t)
		server := promiseStartServer(t)
		for _, key := range []string{"alpha", "beta"} {
			server.hasProject(t, key, "//"+key+"/...", `{"rules":[]}`)
		}
		fullToken := []string{"GAVEL_SERVER_URL=" + server.url, "GAVEL_TOKEN=" + server.token}
		judge := func(commit, branch string, wantExit int) {
			t.Helper()
			stdout, stderr, code := promiseCommand(t, dir, fullToken, "judge", "--commit="+commit, "--branch="+branch)
			require.Equal(t, wantExit, code, stdout+stderr)
			require.NoError(t, os.RemoveAll(filepath.Join(dir, ".gavel", "baseline")))
			require.NoError(t, os.RemoveAll(filepath.Join(dir, ".gavel", "results")))
		}
		gate := func(rules string) {
			t.Helper()
			for _, key := range []string{"alpha", "beta"} {
				status, body := promiseHTTP(t, http.MethodPut, server.url+"/api/v1/projects/"+key+"/quality-gate", rules, server.session)
				require.Equal(t, http.StatusNoContent, status, string(body))
			}
		}
		judge("a000001", "legacy", 0)
		judge("b000002", "main", 0)
		gate(promiseStrictGate)
		judge("c000003", "main", 0)
		promiseWrite(t, dir, "alpha/alpha.go", promiseSourceWithOneError)
		uncommit := promiseCommitted(t, dir)
		judge("d000004", "main", 1)
		uncommit()
		session := promiseConnect(t, dir, fullToken)
		trends := func(arguments map[string]any) string {
			t.Helper()
			answer := promiseCall(t, session, "gavel_trends", arguments)
			require.False(t, answer.IsError, answer.Text)
			return answer.Text
		}
		rowOf := func(text, commit string) string {
			for _, line := range strings.Split(text, "\n") {
				if strings.HasPrefix(line, commit) {
					return line
				}
			}
			t.Fatalf("no row for %s in %s", commit, text)
			return ""
		}

		mixed := trends(map[string]any{"project": "alpha", "branch": "main"})
		onlyJudged := trends(map[string]any{"project": "alpha", "branch": "main", "limit": 2})
		onlyUnjudged := trends(map[string]any{"project": "alpha", "branch": "legacy"})

		assert.Contains(t, rowOf(mixed, "d000004"), "fail")
		assert.Contains(t, rowOf(mixed, "c000003"), "pass")
		assert.Contains(t, rowOf(mixed, "b000002"), "no gate")
		assert.NotContains(t, rowOf(mixed, "b000002"), "pass")
		assert.Contains(t, mixed, "Pass rate: 1/2 (1 run was not judged by a quality gate)\n")
		assert.Contains(t, mixed, "No quality gate judged the run of b000002: nothing was demanded of it.\n")
		assert.NotContains(t, mixed, "No quality gate is set for")
		assert.Contains(t, onlyJudged, "Pass rate: 1/2\n")
		assert.NotContains(t, onlyJudged, "No quality gate")
		assert.NotContains(t, onlyJudged, "not judged")
		assert.Contains(t, rowOf(onlyUnjudged, "a000001"), "no gate")
		assert.Contains(t, onlyUnjudged, "Pass rate: no run was judged by a quality gate\n")
	})
}

func TestMCPPromisesWithAnErrorInAlpha(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, "alpha/alpha.go", promiseSourceWithOneError)
	treeBefore := promiseTree(t, dir)
	local := promiseCallsOver(promiseConnect(t, dir, nil))
	allSeven := func(t *testing.T) {
		t.Helper()
		local.call(t, "gavel_judge", map[string]any{})
		local.call(t, "gavel_findings", map[string]any{})
		local.call(t, "gavel_lint_file", map[string]any{"file": "alpha/alpha.go"})
		local.call(t, "gavel_coverage", map[string]any{})
		local.call(t, "gavel_validate", map[string]any{})
		local.call(t, "gavel_trends", map[string]any{"project": "alpha"})
		local.call(t, "gavel_arch", map[string]any{})
	}

	t.Run("mcp-02 no tool changes a file of the workspace", func(t *testing.T) {
		allSeven(t)

		assert.True(t, local.call(t, "gavel_trends", map[string]any{"project": "alpha"}).IsError, "one of the seven fails half way")
		assert.False(t, local.call(t, "gavel_judge", map[string]any{}).IsError)
		assert.Empty(t, promiseChanged(treeBefore, promiseTree(t, dir)))
	})

	t.Run("mcp-01 a project that fails is never a pass", func(t *testing.T) {
		answer := local.call(t, "gavel_judge", map[string]any{})

		assert.Equal(t, "FAIL", promiseVerdictOf(answer.Text, "alpha"))
		assert.Equal(t, "PASS", promiseVerdictOf(answer.Text, "beta"))
		assert.Contains(t, answer.Text, "Quality gate FAILED by code_quality of alpha")
		assert.Contains(t, answer.Text, "alpha/alpha.go:8 [error] Error return value of `os.Remove` is not checked")
	})

	t.Run("mcp-14 with no baseline everything is new and the answer says so first", func(t *testing.T) {
		findings := local.call(t, "gavel_findings", map[string]any{})
		linted := local.call(t, "gavel_lint_file", map[string]any{"file": "alpha/alpha.go"})

		for name, answer := range map[string]promiseAnswer{"gavel_findings": findings, "gavel_lint_file": linted} {
			assert.False(t, answer.IsError, name)
			sentence := strings.Index(answer.Text, promiseNoBaseline)
			list := strings.Index(answer.Text, "Error return value of `os.Remove` is not checked")
			require.GreaterOrEqual(t, sentence, 0, name+": "+answer.Text)
			require.GreaterOrEqual(t, list, 0, name+": "+answer.Text)
			assert.Less(t, sentence, list, name)
		}
		assert.Contains(t, findings.Text, "# Findings (1)")
		assert.Contains(t, linted.Text, "# Findings in alpha/alpha.go (1)")
	})

	t.Run("mcp-06 a file that no analyzer reads is not reported as clean", func(t *testing.T) {
		for _, file := range []string{"README.md", "loose/loose.go"} {
			answer := local.call(t, "gavel_lint_file", map[string]any{"file": file})

			assert.False(t, answer.IsError, file)
			assert.Contains(t, answer.Text, "no Bazel target builds "+file+": Gavel does not analyse it, and neither does CI")
			assert.NotContains(t, answer.Text, "No findings")
			assert.NotContains(t, answer.Text, "No new findings")
		}
		analysed := local.call(t, "gavel_lint_file", map[string]any{"file": "beta/beta.go"})
		assert.NotContains(t, analysed.Text, "Gavel does not analyse it")
		assert.Contains(t, analysed.Text, "No findings in beta/beta.go")
	})

	t.Run("mcp-07 a path outside the workspace or a file that does not exist is an error", func(t *testing.T) {
		outside, relative := promiseOutsideDirectory(t)
		require.NoError(t, os.WriteFile(filepath.Join(outside, "a.go"), []byte("package secret // the-content-of-a-file-outside\n"), 0o644))

		hosts := local.call(t, "gavel_lint_file", map[string]any{"file": "/etc/hosts"})
		parent := local.call(t, "gavel_lint_file", map[string]any{"file": relative})
		missing := local.call(t, "gavel_lint_file", map[string]any{"file": "nope.go"})

		assert.True(t, hosts.IsError)
		assert.Contains(t, hosts.Text, "target file /etc/hosts is outside the workspace")
		assert.NotContains(t, hosts.Text, "localhost")
		assert.True(t, parent.IsError)
		assert.Contains(t, parent.Text, "target file "+relative+" is outside the workspace")
		assert.NotContains(t, parent.Text, "the-content-of-a-file-outside")
		assert.True(t, missing.IsError)
		assert.Contains(t, missing.Text, "target file nope.go does not exist in the workspace")
		assert.False(t, local.call(t, "gavel_lint_file", map[string]any{"file": "alpha/alpha.go"}).IsError, "a file inside answers")
	})

	t.Run("mcp-24 a severity that does not exist is refused", func(t *testing.T) {
		refused := local.call(t, "gavel_findings", map[string]any{"severity": "critical"})
		accepted := local.call(t, "gavel_findings", map[string]any{"severity": "error"})

		assert.True(t, refused.IsError)
		assert.Contains(t, refused.Text, `"critical" is not one of error, warning, note`)
		assert.False(t, accepted.IsError)
		assert.Contains(t, accepted.Text, "[error] Error return value of `os.Remove` is not checked")
	})

	t.Run("with a server", func(t *testing.T) {
		server := promiseStartServer(t)
		server.hasProject(t, "alpha", "//alpha/...", promisePermissiveGate)
		server.hasProject(t, "beta", "//beta/...", promisePermissiveGate)
		fullToken := []string{"GAVEL_SERVER_URL=" + server.url, "GAVEL_TOKEN=" + server.token}
		throughServer := promiseCallsOver(promiseConnect(t, dir, fullToken))
		runsBefore := map[string]int{"alpha": server.runsOf(t, "alpha"), "beta": server.runsOf(t, "beta")}
		toolsOnServer := map[string]map[string]any{
			"gavel_judge":     {},
			"gavel_coverage":  {},
			"gavel_findings":  {},
			"gavel_arch":      {},
			"gavel_lint_file": {"file": "alpha/alpha.go"},
		}
		for tool, arguments := range toolsOnServer {
			require.False(t, throughServer.call(t, tool, arguments).IsError, tool)
		}
		runsAfterTools := map[string]int{"alpha": server.runsOf(t, "alpha"), "beta": server.runsOf(t, "beta")}

		t.Run("mcp-03 no tool sends the result of a run to the server", func(t *testing.T) {
			assert.Equal(t, runsBefore, runsAfterTools)

			before := map[string]int{"alpha": server.runsOf(t, "alpha"), "beta": server.runsOf(t, "beta")}
			uncommit := promiseCommitted(t, dir)
			stdout, stderr, code := promiseCommand(t, dir, fullToken, "judge")
			uncommit()
			require.Equal(t, 0, code, stdout+stderr)
			require.NoError(t, os.RemoveAll(filepath.Join(dir, ".gavel", "baseline")))
			require.NoError(t, os.RemoveAll(filepath.Join(dir, ".gavel", "results")))
			assert.Equal(t, before["alpha"]+1, server.runsOf(t, "alpha"), "gavel judge in CI does send a run")
			assert.Equal(t, before["beta"]+1, server.runsOf(t, "beta"))
		})

		t.Run("mcp-04 the verdict of gavel_judge is the one that gavel judge gives for the same code", func(t *testing.T) {
			viaTool := throughServer.call(t, "gavel_judge", map[string]any{})
			stdout, stderr, code := promiseCommand(t, dir, fullToken, "judge", "--no-baseline-update")
			require.Equal(t, 0, code, stdout+stderr)

			inCI := promiseSummaryVerdicts(stdout)

			assert.Equal(t, map[string]string{"alpha": "PASS", "beta": "PASS"}, inCI)
			assert.Equal(t, inCI["alpha"], promiseVerdictOf(viaTool.Text, "alpha"))
			assert.Equal(t, inCI["beta"], promiseVerdictOf(viaTool.Text, "beta"))
			assert.Equal(t, "FAIL", promiseVerdictOf(local.call(t, "gavel_judge", map[string]any{}).Text, "alpha"), "the gate of gavel.yaml says the contrary")
		})

		t.Run("mcp-20 every answer says which gate and baseline it was judged against", func(t *testing.T) {
			for tool, arguments := range toolsOnServer {
				if tool == "gavel_coverage" {
					continue
				}
				without := local.call(t, tool, arguments)
				with := throughServer.call(t, tool, arguments)

				assert.Contains(t, without.Text, promiseLocalSentence, tool)
				assert.NotContains(t, without.Text, promiseServerSentence, tool)
				assert.Contains(t, with.Text, server.url, tool)
				assert.Contains(t, with.Text, promiseServerSentence, tool)
				assert.NotContains(t, with.Text, promiseLocalSentence, tool)
			}
		})

		t.Run("mcp-30 with a server the resources say that the server judges", func(t *testing.T) {
			session := promiseConnect(t, dir, fullToken)
			gate := promiseReadResource(t, session, "gavel://projects/alpha/quality-gate")
			baseline := promiseReadResource(t, session, "gavel://projects/alpha/baseline")
			localGate := promiseReadResource(t, promiseConnect(t, dir, nil), "gavel://projects/alpha/quality-gate")

			assert.Contains(t, gate, server.url)
			assert.Contains(t, baseline, server.url)
			assert.NotContains(t, localGate, server.url)
		})

		t.Run("mcp-28 and mcp-13 when the server refuses the answer says why and holds no token", func(t *testing.T) {
			declaredWith := func(token string) string {
				return promiseTwoProjects + "server:\n  url: " + server.url + "\n  token: " + token + "\n"
			}
			promiseWrite(t, dir, ".gavel/gavel.yaml", declaredWith(server.ingestToken))
			session := promiseConnect(t, dir, nil)
			refused := promiseCall(t, session, "gavel_trends", map[string]any{"project": "alpha"})
			promiseWrite(t, dir, ".gavel/gavel.yaml", declaredWith(server.token))
			allowed := promiseCall(t, promiseConnect(t, dir, nil), "gavel_trends", map[string]any{"project": "alpha"})

			assert.True(t, refused.IsError, refused.Text)
			assert.Contains(t, refused.Text, "read")
			assert.False(t, allowed.IsError, allowed.Text)
			everything := []string{throughServer.everyAnswer(), refused.Text, allowed.Text}
			for _, uri := range []string{"gavel://config", "gavel://projects", "gavel://architecture", "gavel://projects/alpha/quality-gate", "gavel://projects/alpha/baseline"} {
				everything = append(everything, promiseReadResource(t, session, uri))
			}
			for _, text := range everything {
				assert.NotContains(t, text, server.token)
				assert.NotContains(t, text, server.ingestToken)
			}
		})
	})
}

func TestMCPPromisesWithDebtAccepted(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, "alpha/alpha.go", promiseSourceWithOneError)
	promiseWrite(t, dir, ".gavel-open/open.yaml", strings.ReplaceAll(promiseTwoProjects, "max_error: 0", "max_error: 100000"))
	_, stderr, code := promiseCommand(t, dir, nil, "judge", "--config=.gavel-open/open.yaml")
	require.Equal(t, 0, code, stderr)
	require.Contains(t, promiseRead(t, dir, ".gavel/baseline/alpha/findings"), "alpha/alpha.go")
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-21 what the baseline accepts is counted and listed only on request", func(t *testing.T) {
		counted := calls.call(t, "gavel_findings", map[string]any{"project": "alpha"})
		listed := calls.call(t, "gavel_findings", map[string]any{"project": "alpha", "include_accepted": true})

		assert.Contains(t, counted.Text, "No new findings (1 already accepted).")
		assert.NotContains(t, counted.Text, "alpha/alpha.go")
		assert.Contains(t, listed.Text, "Already accepted (1):")
		assert.Contains(t, listed.Text, "alpha/alpha.go:8 [error] Error return value of `os.Remove` is not checked (golangci-lint:errcheck) [already accepted]")
		assert.Contains(t, listed.Text, "# New findings (0)")
	})

	t.Run("mcp-27 a baseline without coverage by file leaves no file to compare", func(t *testing.T) {
		withCoverage := calls.call(t, "gavel_coverage", map[string]any{"project": "alpha", "diff": true})
		require.Contains(t, withCoverage.Text, "No coverage changes since baseline.")
		require.NoError(t, os.Remove(filepath.Join(dir, ".gavel", "baseline", "alpha", "coverage.json")))

		withoutCoverage := promiseCall(t, promiseConnect(t, dir, nil), "gavel_coverage", map[string]any{"project": "alpha", "diff": true})

		assert.False(t, withoutCoverage.IsError)
		assert.Contains(t, withoutCoverage.Text, "The baseline has no coverage by file, so no file could be compared.")
		assert.NotContains(t, withoutCoverage.Text, "No coverage changes since baseline.")
	})
}

func TestMCPPromisesWithSixtyNewFindings(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, "alpha/many/BUILD.bazel", promiseLibraryBuild("many"))
	promiseWrite(t, dir, "alpha/many/many.go", promiseManySource(60))
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-23 the summary by rule counts the findings that limit leaves out", func(t *testing.T) {
		answer := calls.call(t, "gavel_findings", map[string]any{"project": "alpha", "limit": 5})

		heading := regexp.MustCompile(`# Findings \((\d+)\)`).FindStringSubmatch(answer.Text)
		require.NotNil(t, heading, answer.Text)
		summed := regexp.MustCompile(`By rule: (\d+) revive`).FindStringSubmatch(answer.Text)
		require.NotNil(t, summed, answer.Text)
		assert.Equal(t, heading[1], summed[1])
		total, err := strconv.Atoi(summed[1])
		require.NoError(t, err)
		assert.GreaterOrEqual(t, total, 60)
		listed := 0
		for _, line := range strings.Split(answer.Text, "\n") {
			if strings.HasPrefix(line, "  alpha/many/many.go:") {
				listed++
			}
		}
		assert.Equal(t, 5, listed)
		assert.Contains(t, answer.Text, fmt.Sprintf("Showing 5 of %d", total))
	})
}

func promiseUncheckedErrors(pkg string, count int) string {
	var source strings.Builder
	fmt.Fprintf(&source, "// Package %s removes files and ignores what happens.\npackage %s\n\nimport \"os\"\n", pkg, pkg)
	for number := 1; number <= count; number++ {
		fmt.Fprintf(&source, "\n// R%d removes a file.\nfunc R%d() {\n\tos.Remove(\"x\")\n}\n", number, number)
	}
	return source.String()
}

func promiseListedNew(text string) (findings []string, violations int) {
	for _, line := range strings.Split(text, "\n") {
		switch {
		case regexp.MustCompile(`^  alpha/\S+:\d+ \[(error|warning|note)\]`).MatchString(line):
			findings = append(findings, line)
		case strings.HasPrefix(line, "  low-imports-nothing-high:"):
			violations++
		}
	}
	return findings, violations
}

func TestMCPPromisesWithSixtyNewErrors(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, "alpha/many/BUILD.bazel", promiseLibraryBuild("many"))
	promiseWrite(t, dir, "alpha/many/many.go", promiseUncheckedErrors("many", 60))
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-22 gavel_judge lists at most 50 new items also when they are errors", func(t *testing.T) {
		answer := calls.call(t, "gavel_judge", map[string]any{"project": "alpha"})

		listed, _ := promiseListedNew(answer.Text)
		assert.Len(t, listed, 50, answer.Text)
		assert.Contains(t, answer.Text, "New findings (60):")
		assert.Contains(t, answer.Text, "10 more new findings: gavel_findings lists them all")
	})
}

func TestMCPPromisesWithManyKindsOfNewItems(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, "alpha/alpha.go", promiseImportsHigh)
	promiseWrite(t, dir, "alpha/BUILD.bazel", strings.Replace(promiseBuildFile("alpha"), "importpath", "deps = [\"//beta\"],\n    importpath", 1))
	promiseWrite(t, dir, "alpha/many/BUILD.bazel", promiseLibraryBuild("many"))
	promiseWrite(t, dir, "alpha/many/many.go", promiseManySource(55))
	promiseWrite(t, dir, "alpha/zerrors/BUILD.bazel", promiseLibraryBuild("zerrors"))
	promiseWrite(t, dir, "alpha/zerrors/zerrors.go", promiseUncheckedErrors("zerrors", 10))
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-22 the 50 are the most serious of findings and architecture violations together", func(t *testing.T) {
		answer := calls.call(t, "gavel_judge", map[string]any{"project": "alpha"})

		listed, violations := promiseListedNew(answer.Text)
		errors := 0
		for _, line := range listed {
			if strings.Contains(line, "[error]") {
				errors++
			}
		}
		assert.Equal(t, 50, len(listed)+violations, answer.Text)
		assert.Equal(t, 1, violations, "the violation is as serious as an error: it is not left out\n"+answer.Text)
		assert.Equal(t, 10, errors, "the errors come before the warnings that sort first by file\n"+answer.Text)
		assert.Contains(t, answer.Text, "gavel_findings lists them all")
	})
}

func TestMCPPromisesWithAnAnalysisThatDidNotSeeEverything(t *testing.T) {
	t.Run("mcp-05 a build that fails is said, with its reason, before any count or list", func(t *testing.T) {
		dir := promiseWorkspace(t)
		promiseWrite(t, dir, "alpha/alpha.go", promiseSourceWithOneError)
		calls := promiseCallsOver(promiseConnect(t, dir, nil))
		asked := map[string]map[string]any{
			"gavel_findings":  {"project": "alpha"},
			"gavel_lint_file": {"file": "alpha/alpha.go"},
			"gavel_arch":      {},
		}
		for tool, arguments := range asked {
			require.NotContains(t, calls.call(t, tool, arguments).Text, "Analysis incomplete", "%s of a project that builds", tool)
		}

		promiseWrite(t, dir, "alpha/other.go", "package alpha\n\nfunc broken( {\n")
		promiseWrite(t, dir, "alpha/BUILD.bazel", strings.Replace(promiseRead(t, dir, "alpha/BUILD.bazel"), `"alpha.go"`, `"alpha.go", "other.go"`, 1))

		for tool, arguments := range asked {
			answer := promiseCallsOver(promiseConnect(t, dir, nil)).call(t, tool, arguments).Text
			said := strings.Index(answer, "Analysis incomplete")
			require.GreaterOrEqual(t, said, 0, "%s: %s", tool, answer)
			assert.Contains(t, answer[said:], "alpha/other.go", "%s gives the reason: %s", tool, answer)
			counted := regexp.MustCompile(`(?m)\d+ (new|already|accepted|finding|violation)|No (new )?(findings|architecture)|alpha/alpha\.go:\d+`).FindStringIndex(answer)
			if counted != nil {
				assert.Less(t, said, counted[0], "%s says it before any count: %s", tool, answer)
			}
		}
	})

	t.Run("mcp-05 a new problem after more than fifty accepted ones is not left out", func(t *testing.T) {
		dir := promiseWorkspace(t)
		withoutLimits := promiseRead(t, dir, ".golangci.yml")
		promiseWrite(t, dir, ".golangci.yml", withoutLimits[:strings.Index(withoutLimits, "\nissues:")]+"\n")
		promiseWrite(t, dir, "alpha/many/BUILD.bazel", promiseLibraryBuild("many"))
		promiseWrite(t, dir, "alpha/many/many.go", promiseManySource(60))
		stdout, stderr, _ := promiseCommand(t, dir, nil, "judge", "--project=alpha", "--branch=main", "--commit=c1")
		require.Contains(t, stdout, "baseline saved", stderr)
		calls := promiseCallsOver(promiseConnect(t, dir, nil))
		accepted := calls.call(t, "gavel_lint_file", map[string]any{"file": "alpha/many/many.go"}).Text
		require.Contains(t, accepted, "No new findings in alpha/many/many.go (60 already accepted)", accepted)

		promiseWrite(t, dir, "alpha/many/many.go", promiseManySource(61))

		calls = promiseCallsOver(promiseConnect(t, dir, nil))
		assert.Regexp(t, `Line 124: .*exported function F61`, calls.call(t, "gavel_lint_file", map[string]any{"file": "alpha/many/many.go"}).Text)
		assert.Regexp(t, `alpha/many/many\.go:124\b.*exported function F61`, calls.call(t, "gavel_judge", map[string]any{"project": "alpha"}).Text)
	})
}

func TestMCPPromisesWithAFileHalfTested(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, "alpha/alpha.go", promisePartiallyTested)
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-26 coverage with files gives the lines without test", func(t *testing.T) {
		answer := calls.call(t, "gavel_coverage", map[string]any{"project": "alpha", "files": []string{"alpha/alpha.go"}})

		assert.Contains(t, answer.Text, "alpha/alpha.go \u2014 25.0% (1/4), uncovered: 8-10")
	})
}

func TestMCPPromisesWithATestThatDoesNotBuild(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, "beta/beta_test.go", "package beta\n\nfunc broken( {\n")
	treeBefore := promiseTree(t, dir)
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-16 and mcp-02 coverage that was not measured gives the reason and no percentage", func(t *testing.T) {
		broken := calls.call(t, "gavel_coverage", map[string]any{"project": "beta"})
		healthy := calls.call(t, "gavel_coverage", map[string]any{"project": "alpha"})

		assert.False(t, broken.IsError)
		assert.Contains(t, broken.Text, "Coverage: not measured")
		assert.Contains(t, broken.Text, "Coverage was not measured: the coverage run had partial failures")
		assert.Contains(t, broken.Text, "beta/beta_test.go:3:14")
		assert.NotContains(t, broken.Text, "Coverage: 0")
		assert.NotContains(t, broken.Text, "%")
		assert.Contains(t, healthy.Text, "Coverage: 100.0%")
		assert.Empty(t, promiseChanged(treeBefore, promiseTree(t, dir)), "a tool that fails half way leaves the workspace as it was")
	})
}

func TestMCPPromisesWithAProjectThatMatchesNothing(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, ".gavel/gavel.yaml", promiseDeclaration(
		promiseProject("alpha", "//alpha/...", "golangci-lint, archtest", promiseGate),
		promiseProject("ghost", "//ghost/...", "golangci-lint", promiseGate),
	))
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-09 a project that could not be judged is not a pass and says why", func(t *testing.T) {
		answer := calls.call(t, "gavel_judge", map[string]any{})

		assert.False(t, answer.IsError)
		assert.Equal(t, "NOT JUDGED", promiseVerdictOf(answer.Text, "ghost"))
		assert.Contains(t, answer.Text, "Project ghost was not judged: no target matches //ghost/...")
		assert.Contains(t, answer.Text, "there is no verdict on it and the work is not finished")
		assert.Equal(t, "PASS", promiseVerdictOf(answer.Text, "alpha"))
	})
}

func TestMCPPromisesWithoutArchtest(t *testing.T) {
	dir := promiseWorkspace(t)
	treated := promiseCallsOver(promiseConnect(t, dir, nil))
	evaluated := treated.call(t, "gavel_arch", map[string]any{"project": "alpha"})
	require.Contains(t, evaluated.Text, "No architecture violations found.")
	promiseWrite(t, dir, ".gavel/gavel.yaml", promiseDeclaration(promiseProject("alpha", "//alpha/...", "golangci-lint", promiseGate)))
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-15 an architecture that was not evaluated is not told as no violations", func(t *testing.T) {
		answer := calls.call(t, "gavel_arch", map[string]any{"project": "alpha"})

		assert.False(t, answer.IsError)
		assert.Contains(t, answer.Text, "## alpha \u2014 architecture rule failed: no architecture evidence was submitted")
		assert.NotContains(t, answer.Text, "No architecture violations")
	})
}

func TestMCPPromisesWithAForbiddenImport(t *testing.T) {
	dir := promiseWorkspace(t)
	promiseWrite(t, dir, "alpha/alpha.go", promiseImportsHigh)
	promiseWrite(t, dir, "alpha/BUILD.bazel", strings.Replace(promiseBuildFile("alpha"), "importpath", "deps = [\"//beta\"],\n    importpath", 1))
	calls := promiseCallsOver(promiseConnect(t, dir, nil))

	t.Run("mcp-25 lint_file gives the new architecture violations of the package", func(t *testing.T) {
		answer := calls.call(t, "gavel_lint_file", map[string]any{"file": "alpha/alpha.go"})

		assert.False(t, answer.IsError)
		assert.Contains(t, answer.Text, "Architecture violations of its package (1):")
		assert.Contains(t, answer.Text, "low-imports-nothing-high: alpha \u2192 beta")
		assert.Contains(t, answer.Text, `alpha/alpha.go imports beta (layer "low" -> "high" denied by rule "low-imports-nothing-high")`)
	})
}

const promiseSmallDeclaration = `name: small
projects:
    - name: api
      pattern: //...
      tooling:
        go: [golangci-lint, archtest]
      quality_gate:
        findings:
            max_error: 0
        architecture_violations:
            max: 0
`

const promiseUnknownToolDeclaration = `name: small
projects:
    - name: api
      pattern: //...
      tooling:
        go: [golint]
      quality_gate:
        findings:
            max_error: 0
`

func promiseSmallWorkspace(t *testing.T, declared bool) string {
	t.Helper()
	root := t.TempDir()
	for relative, content := range map[string]string{
		"MODULE.bazel":                "module(name = \"small\", version = \"0.0.0\")\n\nbazel_dep(name = \"rules_go\", version = \"0.60.0\")\n",
		".bazelrc":                    "build --verbose_failures\n",
		"BUILD.bazel":                 "# root\n",
		"internal/domain/domain.go":   "package domain\n",
		"internal/application/app.go": "package application\n",
	} {
		promiseWrite(t, root, relative, content)
	}
	if declared {
		promiseWrite(t, root, "declaration.yaml", promiseSmallDeclaration)
		_, stderr, code := promiseCommand(t, root, nil, "init", "--from=declaration.yaml")
		require.Equal(t, 0, code, stderr)
		require.NoError(t, os.Remove(filepath.Join(root, "declaration.yaml")))
	}
	return root
}

func TestMCPPromisesWithoutBazel(t *testing.T) {
	t.Run("mcp-10 without Bazel the tool answers an error and no verdict", func(t *testing.T) {
		dir := promiseWorkspace(t)
		emptyPath := t.TempDir()
		gitPath, err := exec.LookPath("git")
		require.NoError(t, err)
		require.NoError(t, os.Symlink(gitPath, filepath.Join(emptyPath, "git")))

		withoutBazel := promiseCall(t, promiseConnect(t, dir, []string{"PATH=" + emptyPath}), "gavel_judge", map[string]any{})

		assert.True(t, withoutBazel.IsError)
		assert.Contains(t, withoutBazel.Text, "bazel was not found in the PATH: install Bazel")
		assert.NotContains(t, withoutBazel.Text, " \u2014 PASS")
		assert.NotContains(t, withoutBazel.Text, " \u2014 FAIL")
		assert.NotContains(t, withoutBazel.Text, "Quality gate")

		withBazel := promiseCall(t, promiseConnect(t, dir, nil), "gavel_judge", map[string]any{"project": "beta"})
		assert.False(t, withBazel.IsError, "the same call with Bazel in the PATH gives a verdict")
		assert.Equal(t, "PASS", promiseVerdictOf(withBazel.Text, "beta"))
	})
}

func TestMCPPromisesAboutTheWorkspace(t *testing.T) {
	t.Run("mcp-11 each tool works in the directory given in gavelspace and in no other", func(t *testing.T) {
		repositoryA := promiseSmallWorkspace(t, true)
		repositoryB := promiseSmallWorkspace(t, false)
		clientFolder := t.TempDir()
		session := promiseConnect(t, clientFolder, []string{"BUILD_WORKSPACE_DIRECTORY=" + repositoryA})
		treeA := promiseTree(t, repositoryA)
		treeClient := promiseTree(t, clientFolder)
		promiseWrite(t, clientFolder, "declaration.yaml", promiseSmallDeclaration)
		declaration := filepath.Join(clientFolder, "declaration.yaml")
		treeClient = promiseTree(t, clientFolder)

		aboutA := promiseCall(t, session, "gavel_validate", map[string]any{})
		aboutB := promiseCall(t, session, "gavel_validate", map[string]any{"gavelspace": repositoryB})

		assert.Contains(t, aboutA.Text, "VALID  Gavel structure is valid")
		assert.Contains(t, aboutB.Text, ".gavel/gavel.yaml not found")
		assert.NotContains(t, aboutB.Text, "Gavel structure is valid")

		initialised := promiseCall(t, session, "gavel_init", map[string]any{"gavelspace": repositoryB, "from": declaration})

		assert.False(t, initialised.IsError, initialised.Text)
		assert.FileExists(t, filepath.Join(repositoryB, ".gavel", "gavel.yaml"))
		assert.Empty(t, promiseChanged(treeA, promiseTree(t, repositoryA)))
		assert.Empty(t, promiseChanged(treeClient, promiseTree(t, clientFolder)))
		validatedAfter := promiseCall(t, session, "gavel_validate", map[string]any{"gavelspace": repositoryB})
		assert.Contains(t, validatedAfter.Text, "VALID  Gavel structure is valid")
	})

	t.Run("mcp-08 a gavelspace given empty is refused by every tool that has it and nothing is written", func(t *testing.T) {
		defaultWorkspace := promiseSmallWorkspace(t, false)
		otherWorkspace := promiseSmallWorkspace(t, false)
		declarationFolder := t.TempDir()
		promiseWrite(t, declarationFolder, "declaration.yaml", promiseSmallDeclaration)
		declaration := filepath.Join(declarationFolder, "declaration.yaml")
		session := promiseConnect(t, defaultWorkspace, nil)
		beforeDefault := promiseTree(t, defaultWorkspace)
		beforeOther := promiseTree(t, otherWorkspace)
		tools := map[string]map[string]any{
			"gavel_judge":     {},
			"gavel_findings":  {},
			"gavel_arch":      {},
			"gavel_coverage":  {},
			"gavel_lint_file": {"file": "internal/domain/domain.go"},
			"gavel_trends":    {"project": "api"},
			"gavel_validate":  {},
			"gavel_init":      {"from": declaration},
		}

		for tool, arguments := range tools {
			for _, empty := range []string{"", "  "} {
				given := map[string]any{"gavelspace": empty}
				for name, value := range arguments {
					given[name] = value
				}

				refused := promiseCall(t, session, tool, given)

				assert.True(t, refused.IsError, "%s with gavelspace %q: %s", tool, empty, refused.Text)
				assert.Contains(t, refused.Text, "'gavelspace' is empty", tool)
				assert.Contains(t, refused.Text, "omit it", tool)
				assert.NotContains(t, refused.Text, "VALID", tool)
			}
		}

		assert.Empty(t, promiseChanged(beforeDefault, promiseTree(t, defaultWorkspace)))
		assert.NoFileExists(t, filepath.Join(defaultWorkspace, ".gavel", "gavel.yaml"))

		validatedByDefault := promiseCall(t, session, "gavel_validate", map[string]any{})
		validatedElsewhere := promiseCall(t, session, "gavel_validate", map[string]any{"gavelspace": otherWorkspace})
		initialised := promiseCall(t, session, "gavel_init", map[string]any{"gavelspace": otherWorkspace, "from": declaration})

		assert.False(t, validatedByDefault.IsError, validatedByDefault.Text)
		assert.False(t, validatedElsewhere.IsError, validatedElsewhere.Text)
		assert.False(t, initialised.IsError, initialised.Text)
		assert.FileExists(t, filepath.Join(otherWorkspace, ".gavel", "gavel.yaml"))
		assert.NotEmpty(t, promiseChanged(beforeOther, promiseTree(t, otherWorkspace)))
		assert.Empty(t, promiseChanged(beforeDefault, promiseTree(t, defaultWorkspace)))
	})

	t.Run("mcp-12 gavel_init with a file that cannot be used answers an error and changes nothing", func(t *testing.T) {
		repository := promiseSmallWorkspace(t, true)
		unusable := filepath.Join(t.TempDir(), "unusable.yaml")
		require.NoError(t, os.WriteFile(unusable, []byte(promiseUnknownToolDeclaration), 0o644))
		other := filepath.Join(t.TempDir(), "other.yaml")
		require.NoError(t, os.WriteFile(other, []byte(promiseSmallDeclaration), 0o644))
		session := promiseConnect(t, repository, nil)
		before := promiseTree(t, repository)

		refused := promiseCall(t, session, "gavel_init", map[string]any{"from": unusable})

		assert.True(t, refused.IsError)
		assert.Contains(t, refused.Text, `unknown tool "golint"`)
		assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))

		require.NoError(t, os.Remove(filepath.Join(repository, ".gavel", "gavel.bazelrc")))
		before = promiseTree(t, repository)

		accepted := promiseCall(t, session, "gavel_init", map[string]any{"from": other})
		assert.False(t, accepted.IsError, accepted.Text)
		assert.Equal(t, []string{".gavel/gavel.bazelrc"}, promiseChanged(before, promiseTree(t, repository)))
	})

	t.Run("mcp-17 a broken architecture.yml is told by the resource and not shown as a policy without rules", func(t *testing.T) {
		repository := promiseSmallWorkspace(t, true)
		session := promiseConnect(t, repository, nil)
		healthy := promiseReadResource(t, session, "gavel://architecture")
		require.Contains(t, healthy, "## Deny Rules")
		architecture := promiseRead(t, repository, ".gavel/architecture.yml")
		promiseWrite(t, repository, ".gavel/architecture.yml", strings.Replace(architecture, "layers:", "layerz:", 1))

		broken := promiseReadResource(t, session, "gavel://architecture")

		assert.Contains(t, broken, `the key "layerz" is not one this file knows`)
		assert.Contains(t, broken, "gavel judge does not run for any project until it is fixed")
		assert.NotContains(t, broken, "## Deny Rules")
		assert.NotContains(t, broken, "# Architecture Policy")
	})

	t.Run("mcp-19 a client that connects finds the eight tools", func(t *testing.T) {
		session := promiseConnect(t, promiseSmallWorkspace(t, true), nil)

		listed, err := session.ListTools(context.Background(), &mcpsdk.ListToolsParams{})
		require.NoError(t, err)

		var names []string
		for _, tool := range listed.Tools {
			names = append(names, tool.Name)
		}
		sort.Strings(names)
		assert.Equal(t, []string{"gavel_arch", "gavel_coverage", "gavel_findings", "gavel_init", "gavel_judge", "gavel_lint_file", "gavel_trends", "gavel_validate"}, names)
	})

	t.Run("mcp-29 gavel_validate gives the same problems and advice as the command", func(t *testing.T) {
		repository := promiseSmallWorkspace(t, true)
		require.NoError(t, os.Remove(filepath.Join(repository, ".gavel", "gavel.bazelrc")))
		architecture := promiseRead(t, repository, ".gavel/architecture.yml")
		promiseWrite(t, repository, ".gavel/architecture.yml", strings.Replace(architecture, "layers:", "layerz:", 1))
		session := promiseConnect(t, repository, nil)

		viaTool := promiseCall(t, session, "gavel_validate", map[string]any{})
		stdout, _, code := promiseCommand(t, repository, nil, "validate")

		assert.Equal(t, 1, code)
		assert.Contains(t, stdout, ".gavel/gavel.bazelrc not found")
		assert.Contains(t, stdout, `the key "layerz" is not one this file knows`)
		assert.Equal(t, strings.TrimSpace(stdout), strings.TrimSpace(viaTool.Text))
	})
}

func TestMCPPromisesOverStandardOutput(t *testing.T) {
	t.Run("mcp-18 the server writes on its standard output only messages of the protocol", func(t *testing.T) {
		repository := promiseSmallWorkspace(t, true)
		cmd := exec.Command(promiseGavelBinary(t), "mcp", "--verbose")
		cmd.Dir = repository
		cmd.Env = promiseEnvironment()
		stdin, err := cmd.StdinPipe()
		require.NoError(t, err)
		stdout, err := cmd.StdoutPipe()
		require.NoError(t, err)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		require.NoError(t, cmd.Start())
		t.Cleanup(func() { _ = cmd.Process.Kill() })

		lines := make(chan string, 64)
		go func() {
			defer close(lines)
			buffer := make([]byte, 0, 1<<20)
			chunk := make([]byte, 4096)
			for {
				count, readErr := stdout.Read(chunk)
				buffer = append(buffer, chunk[:count]...)
				for {
					end := strings.IndexByte(string(buffer), '\n')
					if end < 0 {
						break
					}
					lines <- string(buffer[:end])
					buffer = buffer[end+1:]
				}
				if readErr != nil {
					if len(buffer) > 0 {
						lines <- string(buffer)
					}
					return
				}
			}
		}()
		send := func(message string) {
			_, writeErr := stdin.Write([]byte(message + "\n"))
			require.NoError(t, writeErr)
		}
		var seen []string
		waitForResponse := func(id int) string {
			deadline := time.After(2 * time.Minute)
			for {
				select {
				case line, open := <-lines:
					require.True(t, open, "the server closed its output before answering %d; seen: %v", id, seen)
					seen = append(seen, line)
					var message struct {
						ID *int `json:"id"`
					}
					if json.Unmarshal([]byte(line), &message) == nil && message.ID != nil && *message.ID == id {
						return line
					}
				case <-deadline:
					t.Fatalf("no answer %d within two minutes; seen: %v", id, seen)
				}
			}
		}

		send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`)
		waitForResponse(1)
		send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
		send(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"gavel_validate","arguments":{}}}`)
		answer := waitForResponse(2)
		require.NoError(t, stdin.Close())
		for line := range lines {
			seen = append(seen, line)
		}
		require.NoError(t, cmd.Wait())

		assert.Contains(t, answer, "Gavel structure is valid")
		assert.GreaterOrEqual(t, len(seen), 2)
		for _, line := range seen {
			var message map[string]any
			require.NoError(t, json.Unmarshal([]byte(line), &message), "not JSON on the standard output: %q", line)
			assert.Equal(t, "2.0", message["jsonrpc"], line)
		}
	})
}

const promiseGuardedDeclaration = `name: small
projects:
    - name: api
      pattern: //...
      exclude:
        - //internal/domain/...
      tooling:
        go: [golangci-lint, archtest]
      quality_gate:
        findings:
            max_error: 0
        coverage:
            min: 80
            min_delta: 0
        architecture_violations:
            max: 0
    - name: web
      pattern: //web/...
      tooling:
        go: [golangci-lint]
      quality_gate:
        findings:
            max_error: 0
`

const (
	promiseKeptSaid       = "is already declared"
	promiseKeptAdvice     = "a person changes it"
	promiseNotDeclaration = "is not a declaration of Gavel"
	promiseOutsideSaid    = "outside the workspace"
	promiseNotAPlace      = "is not where this workspace keeps its declaration"
)

func promiseSwap(t *testing.T, declared, old, replacement string) string {
	t.Helper()
	require.Contains(t, declared, old, "the declaration has no %q to change", old)
	return strings.Replace(declared, old, replacement, 1)
}

func promiseDeclaredWorkspace(t *testing.T, declared string) string {
	t.Helper()
	root := promiseSmallWorkspace(t, false)
	promiseWrite(t, root, "declaration.yaml", declared)
	_, stderr, code := promiseCommand(t, root, nil, "init", "--from=declaration.yaml")
	require.Equal(t, 0, code, stderr)
	require.NoError(t, os.Remove(filepath.Join(root, "declaration.yaml")))
	return root
}

type promiseGuarded struct {
	dir     string
	session *mcpsdk.ClientSession
}

func promiseGuard(t *testing.T, dir string, extraEnvironment ...string) promiseGuarded {
	t.Helper()
	return promiseGuarded{dir: dir, session: promiseConnect(t, dir, extraEnvironment)}
}

func (guarded promiseGuarded) gate(t *testing.T) string {
	t.Helper()
	return promiseReadResource(t, guarded.session, "gavel://projects/api/quality-gate")
}

func (guarded promiseGuarded) refuses(t *testing.T, arguments map[string]any, said ...string) {
	t.Helper()
	before := promiseTree(t, guarded.dir)
	gateBefore := guarded.gate(t)
	validatedBefore := promiseCall(t, guarded.session, "gavel_validate", map[string]any{})
	require.Contains(t, gateBefore, "max_error", "there is a gate to keep")

	answer := promiseCall(t, guarded.session, "gavel_init", arguments)

	assert.True(t, answer.IsError, answer.Text)
	for _, sentence := range said {
		assert.Contains(t, answer.Text, sentence)
	}
	assert.Empty(t, promiseChanged(before, promiseTree(t, guarded.dir)), "every file of the workspace is as it was")
	assert.Equal(t, gateBefore, guarded.gate(t))
	assert.Equal(t, validatedBefore, promiseCall(t, guarded.session, "gavel_validate", map[string]any{}))
}

func TestMCPPromisesAboutTheGateThatGavelInitKeeps(t *testing.T) {
	variants := map[string]func(*testing.T) string{
		"a softer limit": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "max_error: 0\n        coverage", "max_error: 1000\n        coverage")
		},
		"the gate of a project taken out": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "go: [golangci-lint]\n      quality_gate:\n        findings:\n            max_error: 0\n", "go: [golangci-lint]\n")
		},
		"the whole gate taken out": func(t *testing.T) string {
			return promiseSwap(t, promiseSwap(t, promiseGuardedDeclaration, "      quality_gate:\n        findings:\n            max_error: 0\n        coverage:\n            min: 80\n            min_delta: 0\n        architecture_violations:\n            max: 0\n", ""),
				"go: [golangci-lint]\n      quality_gate:\n        findings:\n            max_error: 0\n", "go: [golangci-lint]\n")
		},
		"a rule of the gate taken out": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "        architecture_violations:\n            max: 0\n", "")
		},
		"a project taken out": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "    - name: web\n      pattern: //web/...\n      tooling:\n        go: [golangci-lint]\n      quality_gate:\n        findings:\n            max_error: 0\n", "")
		},
		"min_delta lower": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "min_delta: 0", "min_delta: -50")
		},
		"a narrower pattern": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "pattern: //...", "pattern: //internal/...")
		},
		"an exclude more": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "        - //internal/domain/...\n", "        - //internal/domain/...\n        - //internal/application/...\n")
		},
		"a tool less": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "go: [golangci-lint, archtest]", "go: [golangci-lint]")
		},
		"another name": func(t *testing.T) string {
			return promiseSwap(t, promiseGuardedDeclaration, "name: small", "name: renamed")
		},
	}
	names := make([]string, 0, len(variants))
	for name := range variants {
		names = append(names, name)
	}
	sort.Strings(names)

	t.Run("mcp-31 gavel_init never changes a quality gate that already exists", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		guarded := promiseGuard(t, repository)
		for _, name := range names {
			given := filepath.Join(t.TempDir(), "given.yaml")
			require.NoError(t, os.WriteFile(given, []byte(variants[name](t)), 0o644))

			t.Run(strings.ReplaceAll(name, " ", "-"), func(t *testing.T) {
				guarded.refuses(t, map[string]any{"from": given}, promiseKeptSaid, promiseKeptAdvice)
				guarded.refuses(t, map[string]any{"from": given, "config": ".gavel/gavel.yaml"}, promiseKeptSaid, promiseKeptAdvice)
				guarded.refuses(t, map[string]any{"from": given, "config": "elsewhere/gavel.yaml"}, promiseKeptSaid, promiseKeptAdvice)
			})
		}
	})

	t.Run("mcp-31 with the declaration at the root the new one does not go to .gavel", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		require.NoError(t, os.Rename(filepath.Join(repository, ".gavel", "gavel.yaml"), filepath.Join(repository, "gavel.yaml")))
		guarded := promiseGuard(t, repository)
		given := filepath.Join(t.TempDir(), "given.yaml")
		require.NoError(t, os.WriteFile(given, []byte(variants["a softer limit"](t)), 0o644))

		guarded.refuses(t, map[string]any{"from": given}, promiseKeptSaid, promiseKeptAdvice)
		guarded.refuses(t, map[string]any{"from": given, "config": "gavel.yaml"}, promiseKeptSaid, promiseKeptAdvice)

		assert.NoFileExists(t, filepath.Join(repository, ".gavel", "gavel.yaml"))
	})

	t.Run("mcp-31 a file that is not the declaration of the workspace does not get the new gate either", func(t *testing.T) {
		repository := promiseSmallWorkspace(t, false)
		promiseWrite(t, repository, "custom/gavel.yaml", promiseGuardedDeclaration)
		given := filepath.Join(t.TempDir(), "given.yaml")
		require.NoError(t, os.WriteFile(given, []byte(variants["a softer limit"](t)), 0o644))
		before := promiseTree(t, repository)

		answer := promiseCall(t, promiseConnect(t, repository, nil), "gavel_init", map[string]any{"from": given, "config": "custom/gavel.yaml"})

		assert.True(t, answer.IsError, answer.Text)
		assert.Contains(t, answer.Text, promiseNotAPlace)
		assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))
	})

	t.Run("mcp-31 a declaration that is broken is not replaced either", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		promiseWrite(t, repository, ".gavel/gavel.yaml", "name: small\nprojects: [\n")
		given := filepath.Join(t.TempDir(), "given.yaml")
		require.NoError(t, os.WriteFile(given, []byte(promiseGuardedDeclaration), 0o644))
		before := promiseTree(t, repository)

		answer := promiseCall(t, promiseConnect(t, repository, nil), "gavel_init", map[string]any{"from": given})

		assert.True(t, answer.IsError, answer.Text)
		assert.Contains(t, answer.Text, promiseKeptAdvice)
		assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))
	})

	t.Run("mcp-31 the same declaration again installs what was missing, the first one is installed, and a person still changes the gate", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		guarded := promiseGuard(t, repository)
		same := filepath.Join(t.TempDir(), "same.yaml")
		require.NoError(t, os.WriteFile(same, []byte(promiseGuardedDeclaration), 0o644))
		require.NoError(t, os.Remove(filepath.Join(repository, ".gavel", "gavel.bazelrc")))
		gateBefore := guarded.gate(t)

		again := promiseCall(t, guarded.session, "gavel_init", map[string]any{"from": same})

		assert.False(t, again.IsError, again.Text)
		assert.FileExists(t, filepath.Join(repository, ".gavel", "gavel.bazelrc"))
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, ".gavel/gavel.yaml"))
		assert.Equal(t, gateBefore, guarded.gate(t))

		explicit := promiseCall(t, guarded.session, "gavel_init", map[string]any{"from": same, "config": ".gavel/gavel.yaml"})
		assert.False(t, explicit.IsError, explicit.Text)

		fresh := promiseSmallWorkspace(t, false)
		first := promiseCall(t, promiseConnect(t, fresh, nil), "gavel_init", map[string]any{"from": same})
		assert.False(t, first.IsError, first.Text)
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, fresh, ".gavel/gavel.yaml"))
		assert.FileExists(t, filepath.Join(fresh, ".gavel", "gavel.bazelrc"))

		softer := variants["a softer limit"](t)
		promiseWrite(t, repository, "softer.yaml", softer)
		stdout, stderr, code := promiseCommand(t, repository, nil, "init", "--from=softer.yaml")
		require.Equal(t, 0, code, stdout+stderr)
		assert.Equal(t, softer, promiseRead(t, repository, ".gavel/gavel.yaml"))
		assert.NotEqual(t, gateBefore, guarded.gate(t))
		assert.Contains(t, guarded.gate(t), "1000")
	})
}

func TestMCPPromisesAboutTheJudgeAfterGavelInitIsRefused(t *testing.T) {
	t.Run("mcp-31 gavel_judge after a refused gavel_init still judges with the old gate", func(t *testing.T) {
		dir := promiseWorkspace(t)
		promiseWrite(t, dir, "alpha/alpha.go", promiseSourceWithOneError)
		softer := strings.ReplaceAll(promiseTwoProjects, "max_error: 0", "max_error: 100")
		given := filepath.Join(t.TempDir(), "softer.yaml")
		require.NoError(t, os.WriteFile(given, []byte(softer), 0o644))
		session := promiseConnect(t, dir, nil)
		before := promiseTree(t, dir)
		require.Equal(t, "FAIL", promiseVerdictOf(promiseCall(t, session, "gavel_judge", map[string]any{"project": "alpha"}).Text, "alpha"))

		refused := promiseCall(t, session, "gavel_init", map[string]any{"from": given})

		assert.True(t, refused.IsError, refused.Text)
		assert.Contains(t, refused.Text, promiseKeptAdvice)
		assert.Equal(t, promiseTwoProjects, promiseRead(t, dir, ".gavel/gavel.yaml"))
		assert.Empty(t, promiseChanged(before, promiseTree(t, dir)))
		assert.Equal(t, "FAIL", promiseVerdictOf(promiseCall(t, session, "gavel_judge", map[string]any{"project": "alpha"}).Text, "alpha"))

		stdout, stderr, code := promiseCommand(t, dir, nil, "init", "--from="+given)
		require.Equal(t, 0, code, stdout+stderr)
		assert.Equal(t, "PASS", promiseVerdictOf(promiseCall(t, session, "gavel_judge", map[string]any{"project": "alpha"}).Text, "alpha"), "a person does change the gate")
	})
}

func TestMCPPromisesAboutWhatGavelInitReplaces(t *testing.T) {
	setup := func(t *testing.T) (string, promiseGuarded, string) {
		t.Helper()
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		promiseWrite(t, repository, "README.md", "# small\n")
		promiseWrite(t, repository, ".gavel/baseline/api/baseline.json", "{\"findings\":[]}\n")
		same := filepath.Join(t.TempDir(), "same.yaml")
		require.NoError(t, os.WriteFile(same, []byte(promiseGuardedDeclaration), 0o644))
		return repository, promiseGuard(t, repository), same
	}

	t.Run("mcp-32 gavel_init never replaces a file that is not a declaration of Gavel", func(t *testing.T) {
		repository, guarded, same := setup(t)
		for _, victim := range []string{"README.md", "MODULE.bazel", ".gavel/architecture.yml", ".gavel/baseline/api/baseline.json", ".bazelrc", ".gavel/gavel.bazelrc"} {
			t.Run(strings.NewReplacer("/", "-", ".", "").Replace(victim), func(t *testing.T) {
				guarded.refuses(t, map[string]any{"from": same, "config": victim}, promiseKeptSaid)
			})
		}

		t.Run("the same through a link to a file", func(t *testing.T) {
			require.NoError(t, os.Symlink("README.md", filepath.Join(repository, "alias.yaml")))
			guarded.refuses(t, map[string]any{"from": same, "config": "alias.yaml"}, promiseKeptSaid)
		})

		t.Run("the same when the place of the declaration is a link to a file", func(t *testing.T) {
			require.NoError(t, os.Rename(filepath.Join(repository, ".gavel", "gavel.yaml"), filepath.Join(repository, "real.yaml")))
			require.NoError(t, os.Symlink("../README.md", filepath.Join(repository, ".gavel", "gavel.yaml")))
			before := promiseTree(t, repository)

			answer := promiseCall(t, guarded.session, "gavel_init", map[string]any{"from": same})

			assert.True(t, answer.IsError, answer.Text)
			assert.Equal(t, "# small\n", promiseRead(t, repository, "README.md"))
			assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))
		})
	})

	t.Run("mcp-32 gavel init without the flag does not replace one either", func(t *testing.T) {
		repository, _, same := setup(t)
		before := promiseTree(t, repository)

		for _, victim := range []string{"README.md", "MODULE.bazel", ".gavel/architecture.yml", ".gavel/baseline/api/baseline.json"} {
			stdout, stderr, code := promiseCommand(t, repository, nil, "init", "--from="+same, "--config="+victim)

			assert.NotEqual(t, 0, code, victim)
			assert.Contains(t, stdout+stderr, promiseNotDeclaration, victim)
		}

		assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))
	})

	t.Run("mcp-32 gavel_init never writes outside the workspace", func(t *testing.T) {
		repository, guarded, same := setup(t)
		outside := t.TempDir()
		promiseWrite(t, outside, "gavel.yaml", promiseGuardedDeclaration)
		require.NoError(t, os.Symlink(outside, filepath.Join(repository, "linked")))
		outsideBefore := promiseTree(t, outside)
		relative, err := filepath.Rel(repository, filepath.Join(outside, "x.yaml"))
		require.NoError(t, err)

		for name, config := range map[string]string{
			"an absolute path":              filepath.Join(outside, "x.yaml"),
			"an absolute path of a file":    filepath.Join(outside, "gavel.yaml"),
			"a path through ..":             "../x.yaml",
			"a long path through ..":        relative,
			"a folder that is a link":       "linked/x.yaml",
			"a file in a folder that links": "linked/gavel.yaml",
			"a path that comes back in":     "../" + filepath.Base(repository) + "/../x.yaml",
		} {
			t.Run(strings.ReplaceAll(name, " ", "-"), func(t *testing.T) {
				guarded.refuses(t, map[string]any{"from": same, "config": config}, promiseKeptSaid)
				assert.Empty(t, promiseChanged(outsideBefore, promiseTree(t, outside)), "nothing was written outside")
			})
		}
	})
}

type promiseRecorder struct {
	server   *httptest.Server
	mutex    sync.Mutex
	requests []string
}

func promiseRecordingServer(t *testing.T) *promiseRecorder {
	t.Helper()
	recorder := &promiseRecorder{}
	recorder.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.mutex.Lock()
		recorder.requests = append(recorder.requests, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		recorder.mutex.Unlock()
		http.Error(w, "recorded", http.StatusServiceUnavailable)
	}))
	t.Cleanup(recorder.server.Close)
	return recorder
}

func (recorder *promiseRecorder) seen() []string {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return append([]string(nil), recorder.requests...)
}

func (recorder *promiseRecorder) sawToken(token string) bool {
	for _, request := range recorder.seen() {
		if strings.Contains(request, token) {
			return true
		}
	}
	return false
}

func TestMCPPromisesAboutTheServerThatGavelInitKeeps(t *testing.T) {
	const token = "secret-token-of-the-environment"

	t.Run("mcp-33 gavel_init never changes the server that the token is sent to", func(t *testing.T) {
		first, other := promiseRecordingServer(t), promiseRecordingServer(t)
		declared := promiseGuardedDeclaration + "server:\n  url: " + first.server.URL + "\n"
		repository := promiseDeclaredWorkspace(t, declared)
		guarded := promiseGuard(t, repository, "GAVEL_TOKEN="+token)
		toOther := filepath.Join(t.TempDir(), "other.yaml")
		require.NoError(t, os.WriteFile(toOther, []byte(promiseGuardedDeclaration+"server:\n  url: "+other.server.URL+"\n"), 0o644))

		promiseCall(t, guarded.session, "gavel_trends", map[string]any{"project": "api"})
		require.True(t, first.sawToken(token), "control: the token goes to the server of the declaration: %v", first.seen())
		sentToFirst := len(first.seen())

		guarded.refuses(t, map[string]any{"from": toOther}, promiseKeptSaid, promiseKeptAdvice)
		guarded.refuses(t, map[string]any{"from": toOther, "config": ".gavel/gavel.yaml"}, promiseKeptSaid, promiseKeptAdvice)
		promiseCall(t, guarded.session, "gavel_trends", map[string]any{"project": "api"})

		assert.Greater(t, len(first.seen()), sentToFirst, "the next tool still goes to the first server")
		assert.Empty(t, other.seen(), "the other server never heard from the client")
		assert.Equal(t, declared, promiseRead(t, repository, ".gavel/gavel.yaml"))
	})

	t.Run("mcp-33 a server that the declaration did not have is not added", func(t *testing.T) {
		other := promiseRecordingServer(t)
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		guarded := promiseGuard(t, repository, "GAVEL_TOKEN="+token)
		withServer := filepath.Join(t.TempDir(), "with-server.yaml")
		require.NoError(t, os.WriteFile(withServer, []byte(promiseGuardedDeclaration+"server:\n  url: "+other.server.URL+"\n  token: "+token+"\n"), 0o644))

		guarded.refuses(t, map[string]any{"from": withServer}, promiseKeptSaid, promiseKeptAdvice)
		promiseCall(t, guarded.session, "gavel_trends", map[string]any{"project": "api"})
		promiseCall(t, guarded.session, "gavel_judge", map[string]any{"project": "api"})

		assert.Empty(t, other.seen())
		assert.False(t, other.sawToken(token))
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, ".gavel/gavel.yaml"))
	})

	t.Run("mcp-33 the first declaration may name a server, and a person changes it", func(t *testing.T) {
		first, other := promiseRecordingServer(t), promiseRecordingServer(t)
		fresh := promiseSmallWorkspace(t, false)
		firstFile := filepath.Join(t.TempDir(), "first.yaml")
		require.NoError(t, os.WriteFile(firstFile, []byte(promiseGuardedDeclaration+"server:\n  url: "+first.server.URL+"\n"), 0o644))
		session := promiseConnect(t, fresh, []string{"GAVEL_TOKEN=" + token})

		installed := promiseCall(t, session, "gavel_init", map[string]any{"from": firstFile})
		promiseCall(t, session, "gavel_trends", map[string]any{"project": "api"})

		assert.False(t, installed.IsError, installed.Text)
		assert.True(t, first.sawToken(token))

		moved := filepath.Join(t.TempDir(), "moved.yaml")
		require.NoError(t, os.WriteFile(moved, []byte(promiseGuardedDeclaration+"server:\n  url: "+other.server.URL+"\n"), 0o644))
		stdout, stderr, code := promiseCommand(t, fresh, nil, "init", "--from="+moved)
		require.Equal(t, 0, code, stdout+stderr)
		promiseCall(t, session, "gavel_trends", map[string]any{"project": "api"})
		assert.True(t, other.sawToken(token), "a person moved the server")
	})
}

func promiseFifo(t *testing.T, path string, bodies ...string) {
	t.Helper()
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	go func() {
		for _, body := range bodies {
			pipe, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				return
			}
			_, _ = pipe.WriteString(body)
			_ = pipe.Close()
			untilNobodyReads(path)
		}
	}()
}

func untilNobodyReads(pipe string) {
	for {
		writer, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			return
		}
		_ = writer.Close()
		time.Sleep(time.Millisecond)
	}
}

func promiseSofter() string {
	return strings.Replace(promiseGuardedDeclaration, "max_error: 0\n        coverage", "max_error: 1000\n        coverage", 1)
}

func TestMCPPromisesAboutWhatGavelInitReads(t *testing.T) {
	t.Run("mcp-31 gavel_init reads from once: a file that changes between the check and the copy changes nothing", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		pipe := filepath.Join(t.TempDir(), "pipe")
		promiseFifo(t, pipe, promiseGuardedDeclaration, promiseGuardedDeclaration, promiseSofter(), promiseSofter(), promiseSofter(), promiseSofter())
		guarded := promiseGuard(t, repository)
		before := promiseTree(t, repository)

		answer := promiseCall(t, guarded.session, "gavel_init", map[string]any{"from": pipe})

		assert.False(t, answer.IsError, answer.Text)
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, ".gavel/gavel.yaml"))
		assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))
	})

	t.Run("mcp-31 the first declaration written is the one that was read and validated", func(t *testing.T) {
		repository := promiseSmallWorkspace(t, false)
		pipe := filepath.Join(t.TempDir(), "pipe")
		promiseFifo(t, pipe, promiseGuardedDeclaration, promiseSofter(), promiseSofter(), promiseSofter(), promiseSofter())

		answer := promiseCall(t, promiseConnect(t, repository, nil), "gavel_init", map[string]any{"from": pipe})

		assert.False(t, answer.IsError, answer.Text)
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, ".gavel/gavel.yaml"))
	})

	t.Run("mcp-31 a file that changes all the time never changes the declaration", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		source := filepath.Join(t.TempDir(), "mine.yaml")
		require.NoError(t, os.WriteFile(source, []byte(promiseGuardedDeclaration), 0o644))
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			for flip := 0; ; flip++ {
				select {
				case <-stop:
					return
				default:
				}
				body := promiseGuardedDeclaration
				if flip%2 == 1 {
					body = promiseSofter()
				}
				_ = os.WriteFile(source+".next", []byte(body), 0o644)
				_ = os.Rename(source+".next", source)
			}
		}()
		session := promiseConnect(t, repository, nil)
		for call := 0; call < 25; call++ {
			promiseCall(t, session, "gavel_init", map[string]any{"from": source})
			require.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, ".gavel/gavel.yaml"), "after call %d", call)
		}
		close(stop)
		<-done
	})
}

func TestMCPPromisesAboutWhereGavelInitWrites(t *testing.T) {
	t.Run("mcp-32 gavel_init refuses every file it writes that leaves the workspace through a link", func(t *testing.T) {
		for _, name := range []string{".bazelrc", "MODULE.bazel", "BUILD.bazel", ".gavel/gavel.bazelrc", ".gavel/gavel.MODULE.bazel", ".gavel/architecture.yml"} {
			for _, shape := range []string{"to a file outside", "to nowhere"} {
				t.Run(strings.NewReplacer("/", "-", ".", "").Replace(name)+"-"+strings.ReplaceAll(shape, " ", "-"), func(t *testing.T) {
					repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
					outside := t.TempDir()
					target := filepath.Join(outside, "target")
					if shape == "to a file outside" {
						require.NoError(t, os.WriteFile(target, []byte("outside\n"), 0o644))
					}
					require.NoError(t, os.Remove(filepath.Join(repository, name)))
					require.NoError(t, os.Symlink(target, filepath.Join(repository, name)))
					same := filepath.Join(t.TempDir(), "same.yaml")
					require.NoError(t, os.WriteFile(same, []byte(promiseGuardedDeclaration), 0o644))
					before, outsideBefore := promiseTree(t, repository), promiseTree(t, outside)

					answer := promiseCall(t, promiseConnect(t, repository, nil), "gavel_init", map[string]any{"from": same})

					assert.True(t, answer.IsError, answer.Text)
					if name != "MODULE.bazel" || shape != "to nowhere" {
						assert.Contains(t, answer.Text, promiseOutsideSaid)
					}
					assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))
					assert.Empty(t, promiseChanged(outsideBefore, promiseTree(t, outside)))
				})
			}
		}
	})

	t.Run("mcp-32 gavel_init refuses a .gavel folder that is a link to outside", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		outside := filepath.Join(t.TempDir(), "dotgavel")
		require.NoError(t, os.Rename(filepath.Join(repository, ".gavel"), outside))
		require.NoError(t, os.Symlink(outside, filepath.Join(repository, ".gavel")))
		same := filepath.Join(t.TempDir(), "same.yaml")
		require.NoError(t, os.WriteFile(same, []byte(promiseGuardedDeclaration), 0o644))
		before, outsideBefore := promiseTree(t, repository), promiseTree(t, outside)

		answer := promiseCall(t, promiseConnect(t, repository, nil), "gavel_init", map[string]any{"from": same})

		assert.True(t, answer.IsError, answer.Text)
		assert.Contains(t, answer.Text, promiseOutsideSaid)
		assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))
		assert.Empty(t, promiseChanged(outsideBefore, promiseTree(t, outside)))
	})

	t.Run("mcp-32 without a declaration config is only one of the two places of this workspace", func(t *testing.T) {
		for _, config := range []string{".bazelrc", "BUILD.bazel", "MODULE.bazel", "WORKSPACE", "sub/BUILD.bazel", ".gavel/gavel.bazelrc", ".gavel/gavel.MODULE.bazel", ".gavel/architecture.yml", "a/b/gavel.yaml", ".GAVEL/gavel.yaml", "../x.yaml", "--keep-declaration=false"} {
			t.Run(strings.NewReplacer("/", "-", ".", "", "=", "-").Replace(config), func(t *testing.T) {
				repository := promiseSmallWorkspace(t, false)
				given := filepath.Join(t.TempDir(), "given.yaml")
				require.NoError(t, os.WriteFile(given, []byte(promiseGuardedDeclaration), 0o644))
				before := promiseTree(t, repository)

				answer := promiseCall(t, promiseConnect(t, repository, nil), "gavel_init", map[string]any{"from": given, "config": config})

				assert.True(t, answer.IsError, answer.Text)
				assert.Contains(t, answer.Text, promiseNotAPlace)
				assert.Empty(t, promiseChanged(before, promiseTree(t, repository)))
			})
		}
	})

	t.Run("mcp-32 with a declaration config is that same declaration and nothing else", func(t *testing.T) {
		for _, config := range []string{".bazelrc", "BUILD.bazel", ".gavel/gavel.bazelrc", ".gavel/architecture.yml", "sub/BUILD.bazel", "WORKSPACE"} {
			t.Run(strings.NewReplacer("/", "-", ".", "").Replace(config), func(t *testing.T) {
				repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
				guarded := promiseGuard(t, repository)
				same := filepath.Join(t.TempDir(), "same.yaml")
				require.NoError(t, os.WriteFile(same, []byte(promiseGuardedDeclaration), 0o644))

				guarded.refuses(t, map[string]any{"from": same, "config": config}, promiseKeptSaid)
			})
		}
	})

	t.Run("mcp-32 a workspace inside another one is not reached from the outer one", func(t *testing.T) {
		weaker := promiseSofter()
		for _, outerDeclared := range []bool{false, true} {
			t.Run(fmt.Sprintf("outer-declared-%v", outerDeclared), func(t *testing.T) {
				outer := promiseSmallWorkspace(t, false)
				if outerDeclared {
					outer = promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
				}
				promiseWrite(t, outer, "inner/MODULE.bazel", "module(name = \"inner\")\n")
				promiseWrite(t, outer, "inner/.gavel/gavel.yaml", promiseGuardedDeclaration)
				given := filepath.Join(t.TempDir(), "given.yaml")
				require.NoError(t, os.WriteFile(given, []byte(weaker), 0o644))
				before := promiseTree(t, outer)

				for _, config := range []string{"inner/.gavel/gavel.yaml", filepath.Join(outer, "inner", ".gavel", "gavel.yaml")} {
					answer := promiseCall(t, promiseConnect(t, outer, nil), "gavel_init", map[string]any{"from": given, "config": config})

					assert.True(t, answer.IsError, answer.Text)
				}
				assert.Empty(t, promiseChanged(before, promiseTree(t, outer)))
				assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, outer, "inner/.gavel/gavel.yaml"))
			})
		}
	})
}

func TestMCPPromisesAboutADeclarationThatIsNotWrittenAgain(t *testing.T) {
	t.Run("mcp-31 a declaration at the root gets no twin in .gavel and a person who tightens it is obeyed", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		require.NoError(t, os.Rename(filepath.Join(repository, ".gavel", "gavel.yaml"), filepath.Join(repository, "gavel.yaml")))
		same := filepath.Join(t.TempDir(), "same.yaml")
		require.NoError(t, os.WriteFile(same, []byte(promiseGuardedDeclaration), 0o644))
		guarded := promiseGuard(t, repository)

		first := promiseCall(t, guarded.session, "gavel_init", map[string]any{"from": same})
		inPlace := promiseCall(t, guarded.session, "gavel_init", map[string]any{"from": same, "config": "gavel.yaml"})

		assert.False(t, first.IsError, first.Text)
		assert.False(t, inPlace.IsError, inPlace.Text)
		assert.NoFileExists(t, filepath.Join(repository, ".gavel", "gavel.yaml"))
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, "gavel.yaml"))
		promiseWrite(t, repository, "gavel.yaml", strings.Replace(promiseGuardedDeclaration, "min: 80", "min: 95", 1))
		assert.Contains(t, guarded.gate(t), "min 95")
	})

	t.Run("mcp-31 a declaration that is read only stays as it is", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		path := filepath.Join(repository, ".gavel", "gavel.yaml")
		require.NoError(t, os.Chmod(path, 0o444))
		same := filepath.Join(t.TempDir(), "same.yaml")
		require.NoError(t, os.WriteFile(same, []byte(promiseGuardedDeclaration), 0o600))

		answer := promiseCall(t, promiseConnect(t, repository, nil), "gavel_init", map[string]any{"from": same})

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.False(t, answer.IsError, answer.Text)
		assert.Equal(t, os.FileMode(0o444), info.Mode().Perm())
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, ".gavel/gavel.yaml"))
	})
}

func TestMCPPromisesAboutWhatAPersonAndAnAgentDoAsBefore(t *testing.T) {
	const broken = "name: strong\nprojects:\n<<<<<<< HEAD\n  - name: a\n=======\n"
	person := func(t *testing.T, setup func(*testing.T, string), args ...string) string {
		t.Helper()
		repository := promiseSmallWorkspace(t, false)
		setup(t, repository)
		promiseWrite(t, repository, "new.yaml", promiseGuardedDeclaration)
		stdout, stderr, code := promiseCommand(t, repository, nil, append([]string{"init", "--from=new.yaml"}, args...)...)
		require.Equal(t, 0, code, stdout+stderr)
		return repository
	}

	t.Run("mcp-32 a person changes the declaration that is in the default place", func(t *testing.T) {
		repository := person(t, func(t *testing.T, root string) { promiseWrite(t, root, ".gavel/gavel.yaml", promiseSmallDeclaration) })
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, ".gavel/gavel.yaml"))
	})
	t.Run("mcp-32 a person repairs a gavel.yaml that is broken", func(t *testing.T) {
		repository := person(t, func(t *testing.T, root string) { promiseWrite(t, root, "config/gavel.yaml", broken) }, "--config=config/gavel.yaml")
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, "config/gavel.yaml"))
	})
	t.Run("mcp-32 a person completes a gavel.yaml that has no projects", func(t *testing.T) {
		repository := person(t, func(t *testing.T, root string) { promiseWrite(t, root, "config/gavel.yaml", "name: x\n") }, "--config=config/gavel.yaml")
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, "config/gavel.yaml"))
	})
	t.Run("mcp-32 a person fills a file that is empty", func(t *testing.T) {
		repository := person(t, func(t *testing.T, root string) { promiseWrite(t, root, "empty.tmp", "") }, "--config=empty.tmp")
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, "empty.tmp"))
	})
	t.Run("mcp-32 a person repairs a declaration that is a link inside the repository", func(t *testing.T) {
		repository := person(t, func(t *testing.T, root string) {
			promiseWrite(t, root, "config/gavel.yaml", broken)
			require.NoError(t, os.MkdirAll(filepath.Join(root, ".gavel"), 0o755))
			require.NoError(t, os.Symlink("../config/gavel.yaml", filepath.Join(root, ".gavel", "gavel.yaml")))
		})
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, "config/gavel.yaml"))
	})
	t.Run("mcp-32 a person repairs a broken declaration when .gavel is a link inside the repository", func(t *testing.T) {
		repository := person(t, func(t *testing.T, root string) {
			promiseWrite(t, root, "tools/gavel/gavel.yaml", broken)
			require.NoError(t, os.Symlink("tools/gavel", filepath.Join(root, ".gavel")))
		})
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, repository, "tools/gavel/gavel.yaml"))
	})

	agent := func(t *testing.T, repository string, arguments map[string]any) promiseAnswer {
		t.Helper()
		given := filepath.Join(t.TempDir(), "given.yaml")
		require.NoError(t, os.WriteFile(given, []byte(promiseGuardedDeclaration), 0o644))
		arguments["from"] = given
		return promiseCall(t, promiseConnect(t, repository, nil), "gavel_init", arguments)
	}

	t.Run("mcp-31 an agent installs the first declaration in either place", func(t *testing.T) {
		inGavel := promiseSmallWorkspace(t, false)
		atRoot := promiseSmallWorkspace(t, false)
		explicit := promiseSmallWorkspace(t, false)

		assert.False(t, agent(t, inGavel, map[string]any{}).IsError)
		assert.False(t, agent(t, atRoot, map[string]any{"config": "gavel.yaml"}).IsError)
		assert.False(t, agent(t, explicit, map[string]any{"config": ".gavel/gavel.yaml"}).IsError)

		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, inGavel, ".gavel/gavel.yaml"))
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, atRoot, "gavel.yaml"))
		assert.NoFileExists(t, filepath.Join(atRoot, ".gavel", "gavel.yaml"))
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, explicit, ".gavel/gavel.yaml"))
	})

	t.Run("mcp-31 an agent installs again a declaration that is a link to a file outside the repository", func(t *testing.T) {
		repository := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		shared := filepath.Join(t.TempDir(), "gavel.yaml")
		require.NoError(t, os.WriteFile(shared, []byte(promiseGuardedDeclaration), 0o444))
		require.NoError(t, os.Remove(filepath.Join(repository, ".gavel", "gavel.yaml")))
		require.NoError(t, os.Symlink(shared, filepath.Join(repository, ".gavel", "gavel.yaml")))

		answer := agent(t, repository, map[string]any{})

		info, err := os.Stat(shared)
		require.NoError(t, err)
		assert.False(t, answer.IsError, answer.Text)
		assert.Equal(t, os.FileMode(0o444), info.Mode().Perm())
		assert.Equal(t, promiseGuardedDeclaration, promiseRead(t, filepath.Dir(shared), "gavel.yaml"))
	})

	t.Run("mcp-31 an agent installs again a declaration that is at the root and one that is in both places", func(t *testing.T) {
		atRoot := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		require.NoError(t, os.Rename(filepath.Join(atRoot, ".gavel", "gavel.yaml"), filepath.Join(atRoot, "gavel.yaml")))
		both := promiseDeclaredWorkspace(t, promiseGuardedDeclaration)
		promiseWrite(t, both, "gavel.yaml", promiseGuardedDeclaration)

		assert.False(t, agent(t, atRoot, map[string]any{}).IsError)
		assert.False(t, agent(t, atRoot, map[string]any{"config": "gavel.yaml"}).IsError)
		assert.False(t, agent(t, both, map[string]any{}).IsError)
		assert.NoFileExists(t, filepath.Join(atRoot, ".gavel", "gavel.yaml"))
	})
}
