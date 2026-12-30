//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	acceptedGitHubToken = "good-token"
	reportedCommit      = "c1"
	laterCommit         = "c2"
	reportedRepository  = "octo/repo"
	foreignComments     = 135

	markBridgeBuild = "exports_files([\"mark.py\"])\n"
	markBridgeRules = `"""Bridge of the scene."""

load("@gavel_tools//lint:bridge.bzl", "GAVEL_ATTR_ASPECTS", "gavel_forward", "gavel_output_name", "gavel_submission")

def _impl(target, ctx):
    if ctx.label.workspace_name or ctx.rule.kind != "go_library" or ctx.label.package != "bridged":
        return gavel_forward(ctx)
    srcs = [f for src in ctx.rule.attr.srcs for f in src.files.to_list() if f.is_source]
    sarif = ctx.actions.declare_file(gavel_output_name(ctx.label, ".mark.sarif"))
    ctx.actions.run_shell(
        inputs = srcs + [ctx.file._py],
        outputs = [sarif],
        command = "/usr/bin/python3 %s %s \"$@\"" % (ctx.file._py.path, sarif.path),
        arguments = [f.path for f in srcs],
        mnemonic = "Mark",
    )
    return gavel_submission(ctx, sarif)

mark_aspect = aspect(
    implementation = _impl,
    attr_aspects = GAVEL_ATTR_ASPECTS,
    attrs = {"_py": attr.label(default = "//tools/lint:mark.py", allow_single_file = True)},
)
`
	markBridgeScript = `import json, sys
out, files = sys.argv[1], sys.argv[2:]
results = []
for path in files:
    for number, line in enumerate(open(path), 1):
        if "// @warning" in line:
            results.append({"ruleId": "mark/m", "level": "warning", "message": {"text": "marked line"}, "locations": [{"physicalLocation": {"artifactLocation": {"uri": path}, "region": {"startLine": number}}}]})
json.dump({"version": "2.1.0", "runs": [{"tool": {"driver": {"name": "mark"}}, "results": results, "invocations": [{"executionSuccessful": True}]}]}, open(out, "w"))
`
	bridgedSource = "// Package bridged has one line that the bridge marks.\npackage bridged\n\n// Marked returns one.\nfunc Marked() int {\n\treturn 1 // @warning\n}\n"
	bridgedLine   = 6
)

func goLibraryBuild(name, importpath string, deps ...string) string {
	quoted := make([]string, 0, len(deps))
	for _, dep := range deps {
		quoted = append(quoted, fmt.Sprintf("%q", dep))
	}
	return fmt.Sprintf(`load("@rules_go//go:def.bzl", "go_library")

go_library(
    name = %q,
    srcs = glob(["*.go"]),
    importpath = %q,
    visibility = ["//visibility:public"],
    deps = [%s],
)
`, name, importpath, strings.Join(quoted, ", "))
}

func unCheckedRemovals(count int) string {
	var source strings.Builder
	source.WriteString("// Package many removes files and forgets the errors.\npackage many\n\nimport \"os\"\n\n// Run removes the files.\nfunc Run() {\n")
	calls := []string{"Remove(\"a\")", "RemoveAll(\"a\")", "Mkdir(\"a\", 0)", "MkdirAll(\"a\", 0)", "Chdir(\"a\")", "Setenv(\"a\", \"b\")", "Unsetenv(\"a\")", "Truncate(\"a\", 0)", "Chmod(\"a\", 0)", "Symlink(\"a\", \"b\")", "Link(\"a\", \"b\")", "Rename(\"a\", \"b\")"}
	for position := 0; position < count; position++ {
		fmt.Fprintf(&source, "\tos.%s\n", calls[position])
	}
	source.WriteString("}\n")
	return source.String()
}

func lineOfRemoval(position int) int {
	return 8 + position
}

type githubCheck struct {
	id          int
	path        string
	payload     map[string]any
	annotations []map[string]any
}

func (check githubCheck) text(field string) string {
	value, _ := check.payload[field].(string)
	return value
}

func (check githubCheck) output(field string) string {
	output, _ := check.payload["output"].(map[string]any)
	value, _ := output[field].(string)
	return value
}

type githubComment struct {
	id   int
	body string
}

type githubRequest struct {
	method string
	path   string
	auth   string
}

type recordingGitHub struct {
	mutex    sync.Mutex
	server   *httptest.Server
	requests []githubRequest
	checks   []*githubCheck
	comments map[string][]*githubComment
	refuse   int
	nextID   int
}

func newRecordingGitHub(t *testing.T, listener net.Listener) *recordingGitHub {
	t.Helper()
	fake := &recordingGitHub{comments: map[string][]*githubComment{}}
	fake.server = httptest.NewUnstartedServer(http.HandlerFunc(fake.serve))
	if listener != nil {
		require.NoError(t, fake.server.Listener.Close())
		fake.server.Listener = listener
	}
	fake.server.Start()
	t.Cleanup(fake.server.Close)
	return fake
}

func startRecordingGitHub(t *testing.T) *recordingGitHub {
	t.Helper()
	return newRecordingGitHub(t, nil)
}

func (fake *recordingGitHub) url() string {
	return fake.server.URL
}

func (fake *recordingGitHub) refusingWith(status int) *recordingGitHub {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.refuse = status
	return fake
}

func (fake *recordingGitHub) crowdedWithComments(path string, count int) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	for position := 0; position < count; position++ {
		fake.nextID++
		fake.comments[path] = append(fake.comments[path], &githubComment{id: fake.nextID, body: fmt.Sprintf("a person wrote %d", position)})
	}
}

func (fake *recordingGitHub) serve(writer http.ResponseWriter, request *http.Request) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	body, _ := io.ReadAll(request.Body)
	auth := request.Header.Get("Authorization")
	fake.requests = append(fake.requests, githubRequest{method: request.Method, path: request.URL.Path, auth: auth})
	reply := func(status int, value any) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		_ = json.NewEncoder(writer).Encode(value)
	}
	if fake.refuse != 0 {
		reply(fake.refuse, map[string]string{"message": "refused on purpose"})
		return
	}
	if auth != "Bearer "+acceptedGitHubToken && auth != "Bearer secret123" {
		reply(http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
		return
	}
	path := request.URL.Path
	switch {
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/check-runs"):
		created := map[string]any{}
		_ = json.Unmarshal(body, &created)
		check := &githubCheck{id: len(fake.checks) + 1, path: path, payload: created}
		check.annotations = annotationsOf(created)
		fake.checks = append(fake.checks, check)
		reply(http.StatusCreated, map[string]any{"id": check.id, "html_url": fmt.Sprintf("%s/check/%d", fake.server.URL, check.id)})
	case request.Method == http.MethodPatch && strings.Contains(path, "/check-runs/"):
		id, _ := strconv.Atoi(path[strings.LastIndex(path, "/")+1:])
		update := map[string]any{}
		_ = json.Unmarshal(body, &update)
		for _, check := range fake.checks {
			if check.id == id {
				check.annotations = append(check.annotations, annotationsOf(update)...)
			}
		}
		reply(http.StatusOK, map[string]any{"id": id, "html_url": fmt.Sprintf("%s/check/%d", fake.server.URL, id)})
	case request.Method == http.MethodGet && strings.HasSuffix(path, "/comments"):
		fake.listComments(writer, request, path)
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/comments"):
		var created struct {
			Body string `json:"body"`
		}
		_ = json.Unmarshal(body, &created)
		fake.nextID++
		fake.comments[path] = append(fake.comments[path], &githubComment{id: fake.nextID, body: created.Body})
		reply(http.StatusCreated, map[string]any{"id": fake.nextID})
	case request.Method == http.MethodPatch && strings.Contains(path, "/issues/comments/"):
		var edited struct {
			Body string `json:"body"`
		}
		_ = json.Unmarshal(body, &edited)
		id, _ := strconv.Atoi(path[strings.LastIndex(path, "/")+1:])
		for _, comments := range fake.comments {
			for _, comment := range comments {
				if comment.id == id {
					comment.body = edited.Body
				}
			}
		}
		reply(http.StatusOK, map[string]any{"id": id})
	default:
		http.NotFound(writer, request)
	}
}

func annotationsOf(payload map[string]any) []map[string]any {
	output, _ := payload["output"].(map[string]any)
	raw, _ := output["annotations"].([]any)
	var annotations []map[string]any
	for _, item := range raw {
		if annotation, ok := item.(map[string]any); ok {
			annotations = append(annotations, annotation)
		}
	}
	return annotations
}

func (fake *recordingGitHub) listComments(writer http.ResponseWriter, request *http.Request, path string) {
	query := request.URL.Query()
	perPage, err := strconv.Atoi(query.Get("per_page"))
	if err != nil || perPage < 1 || perPage > 100 {
		perPage = 30
	}
	page, err := strconv.Atoi(query.Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	all := fake.comments[path]
	from := min((page-1)*perPage, len(all))
	to := min(from+perPage, len(all))
	listed := make([]map[string]any, 0, to-from)
	for _, comment := range all[from:to] {
		listed = append(listed, map[string]any{"id": comment.id, "body": comment.body})
	}
	if to < len(all) {
		next := *request.URL
		next.RawQuery = url.Values{"per_page": {strconv.Itoa(perPage)}, "page": {strconv.Itoa(page + 1)}}.Encode()
		writer.Header().Set("Link", fmt.Sprintf("<%s%s>; rel=\"next\"", fake.server.URL, next.RequestURI()))
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(listed)
}

func (fake *recordingGitHub) received() []githubRequest {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]githubRequest(nil), fake.requests...)
}

func (fake *recordingGitHub) checksReceived() []githubCheck {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	checks := make([]githubCheck, 0, len(fake.checks))
	for _, check := range fake.checks {
		checks = append(checks, *check)
	}
	return checks
}

func (fake *recordingGitHub) onlyCheck(t *testing.T) githubCheck {
	t.Helper()
	checks := fake.checksReceived()
	require.Len(t, checks, 1, "requests: %v", fake.received())
	return checks[0]
}

func (fake *recordingGitHub) commentsOn(path string) []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	var bodies []string
	for _, comment := range fake.comments[path] {
		bodies = append(bodies, comment.body)
	}
	return bodies
}

type savedVerdicts map[string][]byte

func (saved savedVerdicts) of(names ...string) savedVerdicts {
	chosen := savedVerdicts{}
	for _, name := range names {
		content, found := saved[name]
		if !found {
			panic("no saved verdict for " + name)
		}
		chosen[name] = content
	}
	return chosen
}

func (saved savedVerdicts) with(name string, content []byte) savedVerdicts {
	copied := savedVerdicts{}
	for key, value := range saved {
		copied[key] = value
	}
	copied[name] = content
	return copied
}

func resultsFolder(workspace string) string {
	return filepath.Join(workspace, ".gavel", "results")
}

func verdictsSavedIn(t *testing.T, workspace string) savedVerdicts {
	t.Helper()
	saved := savedVerdicts{}
	root := resultsFolder(workspace)
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || entry.Name() != "verdict.json" {
			return walkErr
		}
		relative, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		saved[relative] = content
		return err
	}))
	return saved
}

func savedAs(t *testing.T, workspace string, saved savedVerdicts) {
	t.Helper()
	require.NoError(t, os.RemoveAll(resultsFolder(workspace)))
	for name, content := range saved {
		path := filepath.Join(resultsFolder(workspace), name, "verdict.json")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, content, 0o644))
	}
}

func projectsInTable(summary string) map[string][]string {
	rows := map[string][]string{}
	for _, line := range strings.Split(summary, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		var cells []string
		for _, cell := range strings.Split(strings.Trim(line, "|"), "|") {
			cells = append(cells, strings.TrimSpace(cell))
		}
		rows[cells[0]] = cells
	}
	return rows
}

type reportJudgedProject struct {
	Name            string       `json:"name"`
	FindingsCount   int          `json:"findings_count"`
	ViolationsCount int          `json:"violations_count"`
	Notes           []judgedNote `json:"notes"`
	Newness         struct {
		Comparison string `json:"findings_comparison"`
		New        int    `json:"new_findings"`
		Accepted   int    `json:"accepted_findings"`
	} `json:"newness"`
}

type reportScene struct {
	workspace string
	judged    map[string]reportJudgedProject
	saved     savedVerdicts
	alphaLate []byte
}

func (scene *reportScene) report(t *testing.T, fake *recordingGitHub, environment []string, args ...string) gavelResult {
	t.Helper()
	env := append([]string{"GITHUB_API_URL=" + fake.url(), "GITHUB_TOKEN=" + acceptedGitHubToken, "GITHUB_REPOSITORY=" + reportedRepository}, environment...)
	return runGavelWithEnvironment(t, scene.workspace, env, append([]string{"report"}, args...)...)
}

func (scene *reportScene) with(t *testing.T, saved savedVerdicts) {
	t.Helper()
	savedAs(t, scene.workspace, saved)
}

func buildReportScene(t *testing.T) *reportScene {
	t.Helper()
	workspace := usableWorkspace(t)
	createdFile(t, workspace, "many/many.go", unCheckedRemovals(10))
	createdFile(t, workspace, "many/BUILD.bazel", goLibraryBuild("many", "github.com/example/go-repo/many"))
	createdFile(t, workspace, "bridged/bridged.go", bridgedSource)
	createdFile(t, workspace, "bridged/BUILD.bazel", goLibraryBuild("bridged", "github.com/example/go-repo/bridged"))
	createdFile(t, workspace, "tools/lint/BUILD.bazel", markBridgeBuild)
	createdFile(t, workspace, "tools/lint/mark.bzl", markBridgeRules)
	createdFile(t, workspace, "tools/lint/mark.py", markBridgeScript)
	createdFile(t, workspace, "internal/infrastructure/wide/wide.go", "package wide\n\nconst Name = \"wide\"\n")
	createdFile(t, workspace, "internal/infrastructure/wide/BUILD.bazel", goLibraryBuild("wide", "github.com/example/go-repo/internal/infrastructure/wide"))
	for position := 0; position < wideFiles; position++ {
		createdFile(t, workspace, fmt.Sprintf("internal/domain/wide/f%03d.go", position),
			"package wide\n\nimport _ \"github.com/example/go-repo/internal/infrastructure/wide\"\n")
	}
	createdFile(t, workspace, "internal/domain/wide/BUILD.bazel", goLibraryBuild("wide", "github.com/example/go-repo/internal/domain/wide", "//internal/infrastructure/wide"))
	createdFile(t, workspace, "failing/failing.go", strings.ReplaceAll(sourceWithOneError, "clean", "failing"))
	createdFile(t, workspace, "failing/BUILD.bazel", goLibraryBuild("failing", "github.com/example/go-repo/failing"))
	createdFile(t, workspace, "second/second.go", "// Package second has nothing to report.\npackage second\n\n// One returns one.\nfunc One() int { return 1 }\n")
	createdFile(t, workspace, "second/BUILD.bazel", goLibraryBuild("second", "github.com/example/go-repo/second"))

	seeding := declared(t, "report-seeding", declaration(gatedProject("ten", "//many/...", goTools, openFindingsGate)))
	seeded := runGavelInDir(t, workspace, "judge", "--config="+seeding, "--commit=c0", "--branch=main", "--json")
	require.Equal(t, 0, seeded.ExitCode, "stdout: %s\nstderr: %s", seeded.Stdout, seeded.Stderr)
	require.Len(t, fingerprintsIn(baselineFilesOf(t, workspace, "ten")["findings"]), 10)
	changedFile(t, workspace, "many/many.go", unCheckedRemovals(11))

	config := declared(t, "report-scene", declaration(
		gatedProject("alpha", "//failing:failing", goTools, openFindingsGate),
		gatedProject("beta", "//second/...", goTools, openFindingsGate),
		gatedProject("team/app", "//failing/...", goTools, strictFindingsGate),
		gatedProject("ghost", "//ghost/...", goTools, openFindingsGate),
		gatedProject("broke", "//broken:broken", goTools, openFindingsGate),
		gatedProject("ten", "//many/...", goTools, strictFindingsGate),
		gatedProject("wide", "//internal/domain/wide/...", goTools, wideGate),
		bridgedProject(),
	))
	judged := runGavelInDir(t, workspace, "judge", "--config="+config, "--commit="+reportedCommit, "--branch=main", "--no-baseline-update", "--json")
	require.Equal(t, 1, judged.ExitCode, "stdout: %s\nstderr: %s", judged.Stdout, judged.Stderr)
	var answer struct {
		Projects []reportJudgedProject `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(judged.Stdout), &answer))
	scene := &reportScene{workspace: workspace, judged: map[string]reportJudgedProject{}, saved: verdictsSavedIn(t, workspace)}
	for _, project := range answer.Projects {
		scene.judged[project.Name] = project
	}
	require.Len(t, scene.judged, 8)

	later := runGavelInDir(t, workspace, "judge", "--config="+config, "--commit="+laterCommit, "--branch=main", "--no-baseline-update", "--project=alpha")
	require.Equal(t, 0, later.ExitCode, "stdout: %s\nstderr: %s", later.Stdout, later.Stderr)
	scene.alphaLate = verdictsSavedIn(t, workspace)["alpha"]
	return scene
}

const wideFiles = 400

const wideGate = `        findings:
            max_error: 100000
            max_warning: 100000
        architecture_violations:
            max: 0
`

func bridgedProject() string {
	return `    - name: bridged
      pattern: //bridged/...
      tooling:
        go: [golangci-lint]
      bridges:
        - name: mark
          aspect: "//tools/lint:mark.bzl%mark_aspect"
          sarif_suffix: .mark.sarif
      quality_gate:
        findings:
            max_error: 100000
            max_warning: 100000
`
}

func lanAddress() string {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && !network.IP.IsLoopback() && network.IP.To4() != nil {
			return network.IP.String()
		}
	}
	return ""
}

func rowFor(t *testing.T, summary, project string) []string {
	t.Helper()
	rows := projectsInTable(summary)
	require.Contains(t, rows, project, "the table of the check: %s", summary)
	return rows[project]
}

func columnOf(t *testing.T, summary, header string) int {
	t.Helper()
	for position, cell := range projectsInTable(summary)["Project"] {
		if cell == header {
			return position
		}
	}
	t.Fatalf("no column %q in %s", header, summary)
	return -1
}

func requestPaths(fake *recordingGitHub) []string {
	var paths []string
	for _, request := range fake.received() {
		paths = append(paths, request.method+" "+request.path)
	}
	return paths
}

func keysOf(saved savedVerdicts) []string {
	names := make([]string, 0, len(saved))
	for name := range saved {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func annotatedLines(check githubCheck) []int {
	var lines []int
	for _, annotation := range check.annotations {
		line, _ := annotation["start_line"].(float64)
		lines = append(lines, int(line))
	}
	sort.Ints(lines)
	return lines
}

func TestReportPromises(t *testing.T) {
	scene := buildReportScene(t)
	require.ElementsMatch(t, []string{"alpha", "beta", "team/app", "ghost", "broke", "ten", "wide", "bridged"}, keysOf(scene.saved))

	reported := func(t *testing.T, saved savedVerdicts, environment []string, args ...string) (*recordingGitHub, gavelResult) {
		t.Helper()
		scene.with(t, saved)
		fake := startRecordingGitHub(t)
		return fake, scene.report(t, fake, environment, args...)
	}
	delivered := func(t *testing.T, saved savedVerdicts, args ...string) githubCheck {
		t.Helper()
		fake, result := reported(t, saved, nil, args...)
		require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
		return fake.onlyCheck(t)
	}

	t.Run("report-01 and report-15 a failed verdict is a failed check and the command still ends well", func(t *testing.T) {
		require.Equal(t, "success", delivered(t, scene.saved.of("alpha")).text("conclusion"))

		fake, result := reported(t, scene.saved.of("team/app"), nil)

		check := fake.onlyCheck(t)
		assert.Equal(t, "failure", check.text("conclusion"))
		assert.Equal(t, "Gavel: quality gate failed", check.output("title"))
		assert.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	})

	t.Run("report-02 one project of several that fails fails the check and is named", func(t *testing.T) {
		require.Equal(t, "success", delivered(t, scene.saved.of("alpha", "beta")).text("conclusion"))

		check := delivered(t, scene.saved.of("alpha", "beta", "team/app"))

		assert.Equal(t, "failure", check.text("conclusion"))
		summary := check.output("summary")
		assert.Contains(t, rowFor(t, summary, "team/app")[1], "fail")
		assert.Contains(t, rowFor(t, summary, "alpha")[1], "pass")
		assert.Contains(t, rowFor(t, summary, "beta")[1], "pass")
	})

	t.Run("report-03 a project that could not be judged is not a pass and says why", func(t *testing.T) {
		require.Equal(t, "not_judged", scene.judged["ghost"].Notes[0].Code)

		check := delivered(t, scene.saved.of("alpha", "ghost"))

		assert.Equal(t, "failure", check.text("conclusion"))
		assert.Equal(t, "Gavel: 1 project could not be judged", check.output("title"))
		assert.Contains(t, rowFor(t, check.output("summary"), "ghost")[1], "not judged")
		assert.Contains(t, check.output("summary"), "no target matches //ghost/...: check the pattern of the project")
	})

	t.Run("report-04 a saved verdict that cannot be read fails the check and names its project", func(t *testing.T) {
		require.Equal(t, "success", delivered(t, scene.saved.of("alpha", "beta")).text("conclusion"))

		check := delivered(t, scene.saved.of("alpha", "beta").with("beta", []byte("{}")))

		assert.Equal(t, "failure", check.text("conclusion"))
		unreadable := check.output("summary")
		require.Contains(t, unreadable, "could not be read")
		assert.Contains(t, unreadable[strings.Index(unreadable, "could not be read"):], "beta")
	})

	t.Run("report-05 with no saved verdict it stops, says to judge first and sends nothing", func(t *testing.T) {
		fake, withVerdict := reported(t, scene.saved.of("alpha"), nil)
		require.Equal(t, 0, withVerdict.ExitCode)
		require.Len(t, fake.checksReceived(), 1)

		fake, result := reported(t, savedVerdicts{}, nil)

		assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
		assert.Contains(t, result.Stdout+result.Stderr, "run `gavel judge` first")
		assert.Empty(t, fake.received())
	})

	t.Run("report-07 without --project a project whose verdict is of an older commit is not in the check", func(t *testing.T) {
		both := delivered(t, scene.saved.of("alpha", "beta"))
		require.Contains(t, projectsInTable(both.output("summary")), "beta")

		check := delivered(t, scene.saved.of("alpha", "beta").with("alpha", scene.alphaLate))

		rows := projectsInTable(check.output("summary"))
		assert.Contains(t, rows, "alpha")
		assert.NotContains(t, rows, "beta")
		assert.NotContains(t, check.output("summary"), "beta")
		assert.Equal(t, laterCommit, check.text("head_sha"))
	})

	t.Run("report-08 when GitHub refuses or does not answer the exit code is 1 and the text says why", func(t *testing.T) {
		scene.with(t, scene.saved.of("alpha"))
		good := startRecordingGitHub(t)
		require.Equal(t, 0, scene.report(t, good, nil).ExitCode)
		require.Len(t, good.checksReceived(), 1)

		badToken := startRecordingGitHub(t)
		refusedToken := scene.report(t, badToken, nil, "--github-token=bad")
		assert.Equal(t, 1, refusedToken.ExitCode, "stdout: %s\nstderr: %s", refusedToken.Stdout, refusedToken.Stderr)
		assert.Contains(t, refusedToken.Stdout+refusedToken.Stderr, "401")
		assert.Empty(t, badToken.checksReceived())

		failing := startRecordingGitHub(t).refusingWith(http.StatusInternalServerError)
		failed := scene.report(t, failing, nil)
		assert.Equal(t, 1, failed.ExitCode, "stdout: %s\nstderr: %s", failed.Stdout, failed.Stderr)
		assert.Contains(t, failed.Stdout+failed.Stderr, "500")

		closed := runGavelWithEnvironment(t, scene.workspace, []string{"GITHUB_API_URL=http://" + freeAddress(t), "GITHUB_TOKEN=" + acceptedGitHubToken, "GITHUB_REPOSITORY=" + reportedRepository}, "report")
		assert.Equal(t, 1, closed.ExitCode, "stdout: %s\nstderr: %s", closed.Stdout, closed.Stderr)
		assert.Contains(t, closed.Stdout+closed.Stderr, "connection refused")
	})

	t.Run("report-09 an address of GitHub that is neither https nor on this machine is refused", func(t *testing.T) {
		scene.with(t, scene.saved.of("alpha"))
		listener, err := net.Listen("tcp", "0.0.0.0:0")
		require.NoError(t, err)
		fake := newRecordingGitHub(t, listener)
		port := listener.Addr().(*net.TCPAddr).Port
		onThisMachine := fmt.Sprintf("http://127.0.0.1:%d", port)
		control := runGavelWithEnvironment(t, scene.workspace, []string{"GITHUB_API_URL=" + onThisMachine, "GITHUB_TOKEN=" + acceptedGitHubToken, "GITHUB_REPOSITORY=" + reportedRepository}, "report")
		require.Equal(t, 0, control.ExitCode, "stdout: %s\nstderr: %s", control.Stdout, control.Stderr)
		require.Len(t, fake.checksReceived(), 1)
		before := len(fake.received())

		ownNetwork := lanAddress()
		require.NotEmpty(t, ownNetwork, "this machine has no address on a network, so the refusal of a reachable plain http address cannot be shown")
		for _, address := range []string{"http://example.com", fmt.Sprintf("http://%s:%d", ownNetwork, port)} {
			result := runGavelWithEnvironment(t, scene.workspace, []string{"GITHUB_API_URL=" + address, "GITHUB_TOKEN=" + acceptedGitHubToken, "GITHUB_REPOSITORY=" + reportedRepository}, "report")
			assert.Equal(t, 1, result.ExitCode, "%s: stdout: %s\nstderr: %s", address, result.Stdout, result.Stderr)
			assert.Contains(t, result.Stdout+result.Stderr, "must be https", address)
		}
		assert.Len(t, fake.received(), before, "nothing reached the address of this machine that is not https")
	})

	t.Run("report-10 the help never prints the token", func(t *testing.T) {
		fake, delivery := reported(t, scene.saved.of("alpha"), []string{"GITHUB_TOKEN=secret123"})
		require.Equal(t, 0, delivery.ExitCode, "stdout: %s\nstderr: %s", delivery.Stdout, delivery.Stderr)
		require.NotEmpty(t, fake.received())
		require.Equal(t, "Bearer secret123", fake.received()[0].auth, "the command does know the token of the environment")

		fromEnvironment := scene.report(t, fake, []string{"GITHUB_TOKEN=secret123"}, "--help")
		fromFlag := scene.report(t, fake, nil, "--github-token=secret123", "--help")

		for name, help := range map[string]gavelResult{"environment": fromEnvironment, "flag": fromFlag} {
			assert.Equal(t, 0, help.ExitCode, name)
			assert.Contains(t, help.Stdout, "--github-token", name)
			assert.NotContains(t, help.Stdout+help.Stderr, "secret123", name)
		}
	})

	t.Run("report-11 the check prints every warning that the verdict carries", func(t *testing.T) {
		names := []string{"alpha", "beta", "broke", "team/app"}
		check := delivered(t, scene.saved.of(names...))

		total := 0
		for _, name := range names {
			require.NotEmpty(t, scene.judged[name].Notes, name)
			for _, note := range scene.judged[name].Notes {
				total++
				assert.Contains(t, check.output("summary"), fmt.Sprintf("- `%s`: %s", name, note.Text))
			}
		}
		require.Greater(t, total, 8)
		bullets := 0
		for _, line := range strings.Split(check.output("summary"), "\n") {
			if strings.HasPrefix(line, "- `") {
				bullets++
			}
		}
		assert.Equal(t, total, bullets)
	})

	t.Run("report-12 a report too long for GitHub says how many architecture violations were left out", func(t *testing.T) {

		check := delivered(t, scene.saved.of("wide"))

		summary := check.output("summary")
		assert.Equal(t, "failure", check.text("conclusion"))
		assert.Greater(t, len(summary), 60000)
		shown := strings.Count(summary, "denied by rule")
		last := summary[strings.LastIndex(summary, "\n- ")+3:]
		var left int
		_, err := fmt.Sscanf(last, "… and %d more architecture violations", &left)
		require.NoError(t, err, "the end of the summary: %q", last)
		assert.Equal(t, "… and "+strconv.Itoa(left)+" more architecture violations", strings.TrimSpace(last))
		assert.Positive(t, left)
		assert.Equal(t, wideFiles, shown+left)
	})

	t.Run("report-13 --project given empty is refused", func(t *testing.T) {
		require.Equal(t, "success", delivered(t, scene.saved.of("alpha", "team/app"), "--project=alpha").text("conclusion"))

		for _, args := range [][]string{{"--project="}, {"--project", ""}} {
			fake, result := reported(t, scene.saved.of("alpha", "team/app"), nil, args...)
			assert.Equal(t, 1, result.ExitCode, "%v: stdout: %s\nstderr: %s", args, result.Stdout, result.Stderr)
			assert.Contains(t, result.Stdout+result.Stderr, givenEmpty("project"))
			assert.Empty(t, fake.received())
		}
	})

	t.Run("report-14 it never runs the analysis again", func(t *testing.T) {
		stubs := t.TempDir()
		marker := filepath.Join(stubs, "bazel-was-called")
		require.NoError(t, os.WriteFile(filepath.Join(stubs, "bazel"), []byte("#!/bin/sh\necho called > "+marker+"\nexit 1\n"), 0o755))
		withStub := []string{"PATH=" + stubs + ":/usr/bin:/bin"}

		judging := runGavelWithEnvironment(t, scene.workspace, withStub, "judge", "--config="+filepath.Join(scene.workspace, ".gavel-e2e-configs", "report-scene.yaml"), "--project=alpha", "--commit="+reportedCommit, "--branch=main", "--no-baseline-update")
		require.FileExists(t, marker, "a judge asks bazel, so the stub is the bazel that gavel finds; stdout: %s\nstderr: %s", judging.Stdout, judging.Stderr)
		require.NoError(t, os.Remove(marker))

		fake, result := reported(t, scene.saved.of("alpha"), withStub)

		assert.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
		assert.Len(t, fake.checksReceived(), 1)
		assert.NoFileExists(t, marker)
	})

	t.Run("report-16 the check goes to the commit that judge saved", func(t *testing.T) {
		elsewhere := []string{"GITHUB_SHA=0123456789abcdef0123456789abcdef01234567"}

		fake, result := reported(t, scene.saved.of("alpha"), elsewhere)

		require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
		assert.Equal(t, reportedCommit, fake.onlyCheck(t).text("head_sha"))
	})

	t.Run("report-17 with --commit the check goes to the commit that was given", func(t *testing.T) {
		assert.Equal(t, reportedCommit, delivered(t, scene.saved.of("alpha")).text("head_sha"))

		check := delivered(t, scene.saved.of("alpha"), "--commit=89abcdef89abcdef89abcdef89abcdef89abcdef")

		assert.Equal(t, "89abcdef89abcdef89abcdef89abcdef89abcdef", check.text("head_sha"))
	})

	t.Run("report-18 and report-19 only the new findings are marked unless --new-only=false", func(t *testing.T) {
		ten := scene.judged["ten"]
		require.Equal(t, 11, ten.FindingsCount)
		require.Equal(t, 10, ten.Newness.Accepted)
		require.Equal(t, 1, ten.Newness.New)

		onlyNew := delivered(t, scene.saved.of("ten"))
		every := delivered(t, scene.saved.of("ten"), "--new-only=false")

		assert.Equal(t, []int{lineOfRemoval(10)}, annotatedLines(onlyNew))
		require.NotEmpty(t, onlyNew.annotations)
		assert.Equal(t, "many/many.go", onlyNew.annotations[0]["path"])
		var all []int
		for position := 0; position <= 10; position++ {
			all = append(all, lineOfRemoval(position))
		}
		assert.Equal(t, all, annotatedLines(every))
	})

	t.Run("report-20 without a baseline everything counts as new and the check says there was none", func(t *testing.T) {
		require.Equal(t, "no_baseline", scene.judged["alpha"].Newness.Comparison)
		noBaselineNote := "No baseline to compare with: every finding counts as new."

		without := delivered(t, scene.saved.of("alpha"))
		with := delivered(t, scene.saved.of("ten"))

		assert.Equal(t, strconv.Itoa(scene.judged["alpha"].FindingsCount), rowFor(t, without.output("summary"), "alpha")[columnOf(t, without.output("summary"), "New")])
		assert.Contains(t, without.output("summary"), noBaselineNote)
		assert.NotContains(t, with.output("summary"), noBaselineNote)
	})

	t.Run("report-21 when it is not known what was fixed the column shows a dash and not a zero", func(t *testing.T) {
		check := delivered(t, scene.saved.of("broke", "ten"))

		summary := check.output("summary")
		fixed := columnOf(t, summary, "Fixed")
		assert.Equal(t, "—", rowFor(t, summary, "broke")[fixed])
		assert.Equal(t, "0", rowFor(t, summary, "ten")[fixed])
	})

	t.Run("report-22 and report-23 --pr gives one comment of gavel that a second report amends", func(t *testing.T) {
		comments := "/repos/octo/repo/issues/7/comments"

		without, _ := reported(t, scene.saved.of("alpha"), nil)
		assert.Empty(t, without.commentsOn(comments))

		fake := startRecordingGitHub(t)
		fake.crowdedWithComments(comments, foreignComments)
		scene.with(t, scene.saved.of("team/app"))
		first := scene.report(t, fake, nil, "--pr=7")
		require.Equal(t, 0, first.ExitCode, "stdout: %s\nstderr: %s", first.Stdout, first.Stderr)
		afterFirst := fake.commentsOn(comments)
		require.Len(t, afterFirst, foreignComments+1)
		require.Contains(t, afterFirst[foreignComments], "team/app")
		require.Len(t, fake.checksReceived(), 1)

		scene.with(t, scene.saved.of("alpha"))
		second := scene.report(t, fake, nil, "--pr=7")
		require.Equal(t, 0, second.ExitCode, "stdout: %s\nstderr: %s", second.Stdout, second.Stderr)

		afterSecond := fake.commentsOn(comments)
		require.Len(t, afterSecond, foreignComments+1)
		assert.Equal(t, afterFirst[:foreignComments], afterSecond[:foreignComments])
		assert.Contains(t, afterSecond[foreignComments], "| alpha | ✅ pass |")
		assert.NotContains(t, afterSecond[foreignComments], "team/app")
		assert.Len(t, fake.checksReceived(), 2)
	})

	t.Run("report-24 with --project the check speaks only of that project", func(t *testing.T) {
		both := scene.saved.of("alpha", "team/app")
		whole := delivered(t, both)
		require.Equal(t, "failure", whole.text("conclusion"))
		require.Contains(t, projectsInTable(whole.output("summary")), "alpha")
		require.Contains(t, projectsInTable(whole.output("summary")), "team/app")

		green := delivered(t, both, "--project=alpha")
		red := delivered(t, both, "--project=team/app")

		assert.Equal(t, "success", green.text("conclusion"))
		assert.Contains(t, projectsInTable(green.output("summary")), "alpha")
		assert.NotContains(t, green.output("summary"), "team/app")
		assert.Equal(t, "failure", red.text("conclusion"))
		assert.Contains(t, projectsInTable(red.output("summary")), "team/app")
		assert.NotContains(t, red.output("summary"), "alpha")
	})

	t.Run("report-25 when GITHUB_API_URL is set the check goes to that address", func(t *testing.T) {
		scene.with(t, scene.saved.of("alpha"))
		fake := startRecordingGitHub(t)
		port := strings.TrimPrefix(fake.url(), "http://127.0.0.1:")
		for _, address := range []string{fake.url(), "http://localhost:" + port} {
			before := len(fake.checksReceived())
			environment := []string{"GITHUB_API_URL=" + address, "GITHUB_TOKEN=" + acceptedGitHubToken, "GITHUB_REPOSITORY=" + reportedRepository}

			result := runGavelWithEnvironment(t, scene.workspace, environment, "report")

			assert.Equal(t, 0, result.ExitCode, "%s: stdout: %s\nstderr: %s", address, result.Stdout, result.Stderr)
			assert.Len(t, fake.checksReceived(), before+1, address)
		}
		assert.Contains(t, requestPaths(fake), "POST /repos/octo/repo/check-runs")
	})

	t.Run("report-26 a finding of a bridge is marked as not guaranteed by gavel and one of the catalog is not", func(t *testing.T) {
		check := delivered(t, scene.saved.of("bridged", "team/app"))

		var bridged, catalog []map[string]any
		for _, annotation := range check.annotations {
			if annotation["path"] == "bridged/bridged.go" {
				bridged = append(bridged, annotation)
			} else {
				catalog = append(catalog, annotation)
			}
		}
		require.Len(t, bridged, 1)
		require.Len(t, catalog, 1)
		assert.Equal(t, float64(bridgedLine), bridged[0]["start_line"])
		assert.Contains(t, fmt.Sprint(bridged[0]), "bridge — not guaranteed by gavel")
		assert.NotContains(t, fmt.Sprint(catalog[0]), "not guaranteed by gavel")
	})

	t.Run("report-27 without --repo it uses GITHUB_REPOSITORY", func(t *testing.T) {
		fromVariable, _ := reported(t, scene.saved.of("alpha"), []string{"GITHUB_REPOSITORY=me/test"})
		fromOption, _ := reported(t, scene.saved.of("alpha"), []string{"GITHUB_REPOSITORY=me/test"}, "--repo=me/other")

		assert.Equal(t, "/repos/me/test/check-runs", fromVariable.onlyCheck(t).path)
		assert.Equal(t, "/repos/me/other/check-runs", fromOption.onlyCheck(t).path)
	})

	t.Run("report-28 --to with a place that does not exist is an error", func(t *testing.T) {
		require.Equal(t, "success", delivered(t, scene.saved.of("alpha"), "--to=github-checks").text("conclusion"))

		fake, result := reported(t, scene.saved.of("alpha"), nil, "--to=slack")

		assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
		assert.Contains(t, result.Stdout+result.Stderr, `only "github-checks" is supported`)
		assert.Empty(t, fake.received())
	})

	t.Run("report-29 with --check-name the check has that name", func(t *testing.T) {
		assert.Equal(t, "gavel", delivered(t, scene.saved.of("alpha")).text("name"))

		assert.Equal(t, "quality", delivered(t, scene.saved.of("alpha"), "--check-name=quality").text("name"))
	})

	t.Run("report-30 at the end it prints one line that says whether the check passed or failed", func(t *testing.T) {
		fake, red := reported(t, scene.saved.of("alpha", "team/app"), nil)
		assert.Equal(t, fmt.Sprintf("Reported 2 project(s) to github-checks: %s/check/1 (the check failed)\n", fake.url()), red.Stdout)

		fake, green := reported(t, scene.saved.of("alpha", "beta"), nil)
		assert.Equal(t, fmt.Sprintf("Reported 2 project(s) to github-checks: %s/check/1 (the check passed)\n", fake.url()), green.Stdout)
	})
}
