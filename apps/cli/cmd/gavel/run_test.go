package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const appSource = "package app\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n"
const mainSource = "package app\n\nfunc Sub(a, b int) int {\n\treturn a - b\n}\n"

const smallGavelYAML = `name: small
projects:
  - name: app
    pattern: //app/...
    tooling:
      go: [golangci-lint]
    quality_gate:
      coverage:
        min: 90
`

const smallGavelYAMLWithoutTooling = `name: small
projects:
  - name: app
    pattern: //app/...
    quality_gate:
      coverage:
        min: 90
`

type outcome struct {
	code   int
	stdout string
	stderr string
}

func gavel(t *testing.T, args ...string) outcome {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), newRootCommand(&stderr), args, &stdout, &stderr)
	return outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func workspaceWith(t *testing.T, gavelYAML string) string {
	t.Helper()
	workspace := t.TempDir()
	writeFile(t, filepath.Join(workspace, "MODULE.bazel"), "module(name = \"small\")\nbazel_dep(name = \"gavel_tools\", version = \"0.14.0\")\ninclude(\"//:.gavel/gavel.MODULE.bazel\")\n")
	writeFile(t, filepath.Join(workspace, ".bazelrc"), "common --registry=https://bcr.bazel.build\ncommon --registry=https://raw.githubusercontent.com/gavelcode/registry/main/\ntry-import %workspace%/.gavel/gavel.bazelrc\n")
	writeFile(t, filepath.Join(workspace, ".gavel", "gavel.bazelrc"), "")
	writeFile(t, filepath.Join(workspace, ".gavel", "gavel.MODULE.bazel"), "bazel_dep(name = \"gavel_tools_go\", version = \"0.14.0\")\nbazel_dep(name = \"gavel_tools_rust\", version = \"0.14.0\")\nbazel_dep(name = \"gavel_tools_typescript\", version = \"0.14.0\")\n")
	writeFile(t, filepath.Join(workspace, "BUILD.bazel"), "filegroup(name = \"gavel_lint_config\")\n")
	writeFile(t, filepath.Join(workspace, ".gavel", "gavel.yaml"), gavelYAML)
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", workspace)
	t.Chdir(workspace)
	return workspace
}

func commitWorkspace(t *testing.T, workspace string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=gavel", "-c", "user.email=gavel@example.test", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "initial"},
	} {
		command := exec.CommandContext(t.Context(), "git", args...)
		command.Dir = workspace
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
}

const fakeBazel = `#!/bin/sh
echo "bazel $*" >> "$GAVEL_FAKE_BAZEL_LOG"
if [ "$1" = "info" ]; then
  echo "$GAVEL_FAKE_TESTLOGS"
  exit 0
fi
if [ "$1" = "coverage" ]; then
  echo "INFO: LCOV coverage report is located at $GAVEL_FAKE_COVERAGE_DIR/_coverage_report.dat" >&2
fi
for arg in "$@"; do
  case "$arg" in
    --build_event_json_file=*)
      if [ "$1" = "coverage" ]; then
        cp "$GAVEL_FAKE_BEP" "${arg#--build_event_json_file=}"
      else
        : > "${arg#--build_event_json_file=}"
      fi
      ;;
  esac
done
exit 0
`

func withFakeBazel(t *testing.T, workspace, lcov string) string {
	t.Helper()
	scratch := t.TempDir()
	lcovPath := filepath.Join(scratch, "app.lcov")
	writeFile(t, lcovPath, lcov)
	bep := `{"id":{"testResult":{"label":"//app:app_test","run":1,"shard":1,"attempt":1}},"testResult":{"testActionOutput":[{"name":"test.lcov","uri":"file://` + lcovPath + `"}]}}` + "\n"
	bepPath := filepath.Join(scratch, "bep.json")
	writeFile(t, bepPath, bep)
	coverageDir := filepath.Join(scratch, "_coverage")
	writeFile(t, filepath.Join(coverageDir, "_baseline_report.dat"), instrumentedFilesOf(lcov))
	writeFile(t, filepath.Join(coverageDir, "_coverage_report.dat"), lcov)
	binDir := filepath.Join(scratch, "bin")
	writeFile(t, filepath.Join(binDir, "bazel"), fakeBazel)
	require.NoError(t, os.Chmod(filepath.Join(binDir, "bazel"), 0o755))
	logPath := filepath.Join(scratch, "bazel.log")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GAVEL_FAKE_BAZEL_LOG", logPath)
	t.Setenv("GAVEL_FAKE_BEP", bepPath)
	t.Setenv("GAVEL_FAKE_TESTLOGS", scratch)
	t.Setenv("GAVEL_FAKE_COVERAGE_DIR", coverageDir)
	return logPath
}

func instrumentedFilesOf(lcov string) string {
	var listed strings.Builder
	for _, line := range strings.Split(lcov, "\n") {
		if strings.HasPrefix(line, "SF:") || line == "end_of_record" {
			listed.WriteString(line + "\n")
		}
	}
	return listed.String()
}

func TestVersionIsPrintedWithExitCodeZero(t *testing.T) {
	got := gavel(t, "--version")

	assert.Equal(t, 0, got.code)
	assert.Equal(t, "gavel version dev\n", got.stdout)
	assert.Empty(t, got.stderr)
}

func TestAnUnknownCommandExitsWithOneAndSaysWhy(t *testing.T) {
	got := gavel(t, "no-such-command")

	assert.Equal(t, 1, got.code)
	assert.Contains(t, got.stderr, "unknown command")
}

func TestConfigListsTheProjectsOfTheWorkspace(t *testing.T) {
	workspaceWith(t, smallGavelYAML)

	got := gavel(t, "config")

	require.Equal(t, 0, got.code, got.stderr)
	assert.Contains(t, got.stdout, `"name": "app"`)
	assert.Contains(t, got.stdout, `"pattern": "//app/..."`)
}

func TestValidateAcceptsAWorkspaceWhoseStructureIsComplete(t *testing.T) {
	workspaceWith(t, smallGavelYAML)
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "bazel"), []byte("#!/bin/sh\nexit 0\n"), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	got := gavel(t, "validate")

	assert.Equal(t, 0, got.code, got.stderr)
	assert.Contains(t, got.stdout, "VALID")
}

func TestValidateExitsWithOneWhenTheStructureIsIncomplete(t *testing.T) {
	workspace := workspaceWith(t, smallGavelYAML)
	require.NoError(t, os.Remove(filepath.Join(workspace, ".gavel", "gavel.bazelrc")))

	got := gavel(t, "validate")

	assert.Equal(t, 1, got.code)
	assert.Contains(t, got.stdout, ".gavel/gavel.bazelrc not found")
	assert.Contains(t, got.stderr, "validation failed")
}

func TestACommandThatNeedsAWorkspaceFailsOutsideOfOne(t *testing.T) {
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", t.TempDir())

	got := gavel(t, "judge", "--absolute", "--no-baseline-update")

	assert.Equal(t, 1, got.code)
	assert.NotEmpty(t, got.stderr)
}

func TestAnInvalidConfigurationExitsWithOne(t *testing.T) {
	workspaceWith(t, "name: [unterminated\n")

	got := gavel(t, "config")

	assert.Equal(t, 1, got.code)
	assert.NotEmpty(t, got.stderr)
}

func TestAFileOfTheProjectThatNoTestRunsFailsTheGateAndExitsWithOneWithoutAnErrorMessage(t *testing.T) {
	workspace := workspaceWith(t, smallGavelYAML)
	writeFile(t, filepath.Join(workspace, "app", "app.go"), appSource)
	writeFile(t, filepath.Join(workspace, "app", "main.go"), mainSource)
	commitWorkspace(t, workspace)
	logPath := withFakeBazel(t, workspace, "TN:\nSF:app/app.go\nDA:4,1\nend_of_record\nSF:app/main.go\nend_of_record\n")

	got := gavel(t, "judge", "--absolute", "--no-baseline-update")

	assert.Equal(t, 1, got.code)
	assert.Empty(t, got.stderr, "a failed verdict is an exit code, not an error message")
	assert.Contains(t, got.stdout, "50.0% coverage (min 90.0%); no coverage was recorded for: app/main.go")
	log, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Contains(t, string(log), "--instrumentation_filter=^//app[/:]")
}

func TestAFileOfTheProjectWhoseEveryLineIsAtZeroHitsIsNamedLikeOneWithoutLines(t *testing.T) {
	workspace := workspaceWith(t, smallGavelYAML)
	writeFile(t, filepath.Join(workspace, "app", "app.go"), appSource)
	writeFile(t, filepath.Join(workspace, "app", "main.go"), mainSource)
	commitWorkspace(t, workspace)
	withFakeBazel(t, workspace, "TN:\nSF:app/app.go\nDA:4,1\nend_of_record\nSF:app/main.go\nDA:4,0\nend_of_record\n")

	got := gavel(t, "judge", "--absolute", "--no-baseline-update")

	assert.Equal(t, 1, got.code)
	assert.Contains(t, got.stdout, "50.0% coverage (min 90.0%); no coverage was recorded for: app/main.go")
}

func TestAProjectWhoseEveryFileIsTestedPassesWithExitCodeZero(t *testing.T) {
	workspace := workspaceWith(t, smallGavelYAMLWithoutTooling)
	writeFile(t, filepath.Join(workspace, "app", "app.go"), appSource)
	commitWorkspace(t, workspace)
	withFakeBazel(t, workspace, "TN:\nSF:app/app.go\nDA:4,1\nend_of_record\n")

	got := gavel(t, "judge", "--absolute", "--no-baseline-update")

	assert.Equal(t, 0, got.code, got.stdout+got.stderr)
	assert.NotContains(t, got.stdout, "no coverage was recorded for")
}

func TestAProjectThatDeclaresItsOwnInstrumentationFilterKeepsIt(t *testing.T) {
	workspace := workspaceWith(t, smallGavelYAMLWithoutTooling+"    coverage_options:\n      instrumentation_filter: ^//app/only[/:]\n")
	writeFile(t, filepath.Join(workspace, "app", "app.go"), appSource)
	commitWorkspace(t, workspace)
	logPath := withFakeBazel(t, workspace, "TN:\nSF:app/app.go\nDA:4,1\nend_of_record\n")

	got := gavel(t, "judge", "--absolute", "--no-baseline-update")

	require.Equal(t, 0, got.code, got.stdout+got.stderr)
	log, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Contains(t, string(log), "--instrumentation_filter=^//app/only[/:]")
	assert.NotContains(t, string(log), "--instrumentation_filter=^//app[/:]")
}

const webGavelYAML = `name: small
projects:
  - name: web
    pattern: //web/...
    tooling:
      typescript: [eslint]
    quality_gate:
      coverage:
        min: 50
`

const fullstackGavelYAML = `name: small
projects:
  - name: shop
    pattern: //...
    tooling:
      rust: [clippy]
      typescript: [eslint]
    quality_gate:
      coverage:
        min: 90
`

func withFakeNodeTools(t *testing.T) string {
	t.Helper()
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "node-tools.log")
	for _, name := range []string{"npx", "npm", "pnpm", "yarn", "node", "vitest"} {
		writeFile(t, filepath.Join(binDir, name), "#!/bin/sh\necho \""+name+" $*\" >> \""+logPath+"\"\nexit 0\n")
		require.NoError(t, os.Chmod(filepath.Join(binDir, name), 0o755))
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

func TestATypeScriptProjectThatDeclaresVitestIsMeasuredOnlyThroughBazel(t *testing.T) {
	workspace := workspaceWith(t, webGavelYAML)
	writeFile(t, filepath.Join(workspace, "web", "package.json"), `{"devDependencies":{"vitest":"^3.0.0"}}`)
	writeFile(t, filepath.Join(workspace, "web", "node_modules", ".bin", "vitest"), "#!/bin/sh\n")
	writeFile(t, filepath.Join(workspace, "web", "src", "app.ts"), "export const add = (a: number, b: number) => {\n  return a + b;\n};\n")
	commitWorkspace(t, workspace)
	withFakeBazel(t, workspace, "TN:\nSF:web/src/app.ts\nend_of_record\n")
	nodeLog := withFakeNodeTools(t)

	gavel(t, "judge", "--absolute", "--no-baseline-update")

	launched, err := os.ReadFile(nodeLog)
	if !os.IsNotExist(err) {
		require.NoError(t, err)
	}
	assert.Empty(t, string(launched), "gavel must launch bazel and git, not the tools of a language")
}

func TestATypeScriptFileThatNoTestRunsCountsAsNotCoveredNextToAMeasuredRustCrate(t *testing.T) {
	workspace := workspaceWith(t, fullstackGavelYAML)
	var rust, rustReport strings.Builder
	for line := 1; line <= 18; line++ {
		rust.WriteString("pub fn f" + strconv.Itoa(line) + "() -> u32 { " + strconv.Itoa(line) + " }\n")
		hits := 1
		if line == 18 {
			hits = 0
		}
		rustReport.WriteString("DA:" + strconv.Itoa(line) + "," + strconv.Itoa(hits) + "\n")
	}
	writeFile(t, filepath.Join(workspace, "backend", "src", "lib.rs"), rust.String())
	writeFile(t, filepath.Join(workspace, "frontend", "src", "checkout.ts"), "export const total = (a: number, b: number) => {\n  return a + b;\n};\n")
	commitWorkspace(t, workspace)
	withFakeBazel(t, workspace, "TN:\nSF:backend/src/lib.rs\n"+rustReport.String()+"end_of_record\nSF:frontend/src/checkout.ts\nend_of_record\n")

	got := gavel(t, "judge", "--absolute", "--no-baseline-update")

	assert.Equal(t, 1, got.code, got.stdout+got.stderr)
	assert.Contains(t, got.stdout, "no coverage was recorded for: frontend/src/checkout.ts")
}

func TestNewTypeScriptThatNoTestRunsFailsTheNewCodeCoverageOfAProjectThatDeclaresItEvenIfOnlyRustWasMeasured(t *testing.T) {
	workspace := workspaceWith(t, strings.Replace(fullstackGavelYAML, "        min: 90\n", "        min: 1\n      new_code_coverage:\n        min: 80\n", 1))
	writeFile(t, filepath.Join(workspace, "backend", "src", "lib.rs"), "pub fn one() -> u32 {\n    1\n}\n")
	commitWorkspace(t, workspace)
	writeFile(t, filepath.Join(workspace, "frontend", "src", "pay.ts"), "export const pay = (total: number) => {\n  return total * 2;\n};\n")
	withFakeBazel(t, workspace, "TN:\nSF:backend/src/lib.rs\nDA:1,1\nDA:2,1\nend_of_record\n")

	got := gavel(t, "judge", "--no-baseline-update")

	assert.Equal(t, 1, got.code, got.stdout+got.stderr)
	assert.Contains(t, got.stdout, "new code coverage")
	assert.Contains(t, got.stdout, "frontend/src/pay.ts")
}

type fixedKeys struct{}

func (fixedKeys) KeyOf(context.Context, string) (string, bool, error) { return "key", true, nil }

func TestConnectingToAServerBuildsAClientWithoutCallingIt(t *testing.T) {
	server, serverErr := connectServer("https://gavel.example.test", "token", "shop")
	runs, runsErr := connectRuns(fixedKeys{}, slog.New(slog.DiscardHandler))("https://gavel.example.test", "token")

	require.NoError(t, serverErr)
	assert.NotNil(t, server)
	require.NoError(t, runsErr)
	assert.NotNil(t, runs)
}

type recordingServer struct {
	url         string
	mu          sync.Mutex
	authorizing []string
}

func startRecordingServer(t *testing.T) *recordingServer {
	t.Helper()
	recorder := &recordingServer{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		recorder.mu.Lock()
		recorder.authorizing = append(recorder.authorizing, request.Header.Get("Authorization"))
		recorder.mu.Unlock()
		writer.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	recorder.url = server.URL
	return recorder
}

func (r *recordingServer) headers() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.authorizing...)
}

func declaringServerIn(t *testing.T, url, token string) {
	t.Helper()
	yaml := "name: small\nserver:\n  url: " + url + "\n"
	if token != "" {
		yaml += "  token: " + token + "\n"
	}
	yaml += "projects:\n  - name: app\n    pattern: //app/...\n"
	workspaceWith(t, yaml)
	t.Setenv("GAVEL_SERVER_URL", "")
	t.Setenv("GAVEL_TOKEN", "")
}

func TestTrendsAsksTheServerOfTheFileWithTheTokenOfTheEnvironment(t *testing.T) {
	server := startRecordingServer(t)
	declaringServerIn(t, server.url, "")
	t.Setenv("GAVEL_TOKEN", "env-token")

	got := gavel(t, "trends", "--project", "app")

	assert.Equal(t, 1, got.code, got.stderr)
	require.NotEmpty(t, server.headers())
	assert.Equal(t, "Bearer env-token", server.headers()[0])
	assert.NotContains(t, got.stderr, "env-token")
}

func TestTrendsTheTokenOfTheFlagWinsOverTheOneOfTheFile(t *testing.T) {
	server := startRecordingServer(t)
	declaringServerIn(t, server.url, "file-token")

	gavel(t, "trends", "--project", "app", "--token", "flag-token")

	require.NotEmpty(t, server.headers())
	assert.Equal(t, "Bearer flag-token", server.headers()[0])
}

func TestTrendsTheTokenOfTheFileGoesToTheServerOfTheFile(t *testing.T) {
	server := startRecordingServer(t)
	declaringServerIn(t, server.url, "file-token")

	gavel(t, "trends", "--project", "app")
	gavel(t, "trends", "--project", "app", "--server", server.url+"/")

	require.NotEmpty(t, server.headers())
	for _, header := range server.headers() {
		assert.Equal(t, "Bearer file-token", header)
	}
}

func TestTrendsTheTokenOfTheFileNeverGoesToAnotherServer(t *testing.T) {
	declared := startRecordingServer(t)
	other := startRecordingServer(t)
	declaringServerIn(t, declared.url, "file-token")

	gavel(t, "trends", "--project", "app", "--server", other.url)

	assert.Empty(t, declared.headers())
	require.NotEmpty(t, other.headers())
	for _, header := range other.headers() {
		assert.Empty(t, header)
	}
}

func TestTrendsWithoutAServerSaysWhereToWriteOne(t *testing.T) {
	workspaceWith(t, smallGavelYAML)
	t.Setenv("GAVEL_SERVER_URL", "")
	t.Setenv("GAVEL_TOKEN", "some-token")

	got := gavel(t, "trends", "--project", "app")

	assert.Equal(t, 1, got.code)
	assert.Contains(t, got.stderr, "trends require a Gavel server: set server.url in gavel.yaml, GAVEL_SERVER_URL or --server")
}

func TestTrendsOutsideAWorkspaceUseTheServerGiven(t *testing.T) {
	server := startRecordingServer(t)
	outside := t.TempDir()
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", "")
	t.Chdir(outside)
	t.Setenv("GAVEL_SERVER_URL", "")
	t.Setenv("GAVEL_TOKEN", "")

	gavel(t, "trends", "--project", "app", "--server", server.url, "--token", "tok")
	without := gavel(t, "trends", "--project", "app")

	require.NotEmpty(t, server.headers())
	assert.Equal(t, "Bearer tok", server.headers()[0])
	assert.Contains(t, without.stderr, "trends require a Gavel server")
}

func TestTrendsWithAFileThatCannotBeReadSaysSoUnlessAServerIsGiven(t *testing.T) {
	server := startRecordingServer(t)
	workspaceWith(t, "projects: [not a mapping")
	t.Setenv("GAVEL_SERVER_URL", "")
	t.Setenv("GAVEL_TOKEN", "")

	without := gavel(t, "trends", "--project", "app")
	given := gavel(t, "trends", "--project", "app", "--server", server.url, "--token", "tok")

	assert.Equal(t, 1, without.code)
	assert.Contains(t, without.stderr, "gavel.yaml cannot be read")
	assert.NotContains(t, without.stderr, "trends require a Gavel server")
	assert.Equal(t, 1, given.code)
	require.NotEmpty(t, server.headers())
	assert.Equal(t, "Bearer tok", server.headers()[0])
}

func TestTrendsRefuseAServerThatIsNotAnAddressWithoutPrintingTheToken(t *testing.T) {
	workspaceWith(t, smallGavelYAML)

	got := gavel(t, "trends", "--project", "app", "--server", "https://user:secret@host", "--token", "tok-secret")

	assert.Equal(t, 1, got.code)
	assert.Contains(t, got.stderr, "--server: invalid server")
	assert.NotContains(t, got.stderr, "secret")
}

func TestTrendsAGivenTokenNeverReachesTheServerOfTheFileWhenAnotherServerIsGiven(t *testing.T) {
	declared := startRecordingServer(t)
	other := startRecordingServer(t)
	declaringServerIn(t, declared.url, "file-token")
	t.Setenv("GAVEL_TOKEN", "env-token")

	gavel(t, "trends", "--project", "app", "--server", other.url)
	gavel(t, "trends", "--project", "app", "--server", other.url, "--token", "flag-token")

	assert.Empty(t, declared.headers())
	assert.Equal(t, []string{"Bearer env-token", "Bearer flag-token"}, other.headers())
}

func TestConnectingToGitHubWithoutATokenOrARepositoryIsAnError(t *testing.T) {
	handler, err := connectReports(nil)("", "")

	require.ErrorContains(t, err, "connect to GitHub checks")
	assert.Nil(t, handler)
}
