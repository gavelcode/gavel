//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	jwsSpace        = "jws-space"
	jwsPattern      = "//internal/domain/product/..."
	jwsFirstCommit  = "1111111111111111111111111111111111111111"
	jwsSecondCommit = "2222222222222222222222222222222222222222"
	jwsThirdCommit  = "3333333333333333333333333333333333333333"
)

type jwsProjectDeclared struct {
	name    string
	pattern string
	tooling string
	gate    string
	bridges string
}

type jwsDeclaration struct {
	space         string
	defaultBranch string
	serverURL     string
	serverToken   string
	projects      []jwsProjectDeclared
}

func jwsPermissiveGate() string {
	return jwsYamlGate(100, 100)
}

func jwsYamlGate(maxError, maxWarning int) string {
	return fmt.Sprintf("        findings:\n            max_error: %d\n            max_warning: %d\n            max_note: 100\n", maxError, maxWarning)
}

func (d jwsDeclaration) render() string {
	var b strings.Builder
	space := d.space
	if space == "" {
		space = jwsSpace
	}
	fmt.Fprintf(&b, "name: %s\n", space)
	if d.defaultBranch != "" {
		fmt.Fprintf(&b, "default_branch: %s\n", d.defaultBranch)
	}
	if d.serverURL != "" {
		fmt.Fprintf(&b, "server:\n    url: %s\n", d.serverURL)
		if d.serverToken != "" {
			fmt.Fprintf(&b, "    token: %s\n", d.serverToken)
		}
	}
	b.WriteString("projects:\n")
	for _, p := range d.projects {
		pattern := p.pattern
		if pattern == "" {
			pattern = jwsPattern
		}
		tooling := p.tooling
		if tooling == "" {
			tooling = "golangci-lint"
		}
		gate := p.gate
		if gate == "" {
			gate = jwsPermissiveGate()
		}
		fmt.Fprintf(&b, "    - name: %s\n      pattern: %s\n      tooling:\n        go: [%s]\n", p.name, pattern, tooling)
		if p.bridges != "" {
			b.WriteString(p.bridges)
		}
		fmt.Fprintf(&b, "      quality_gate:\n%s", gate)
	}
	return b.String()
}

type jwsJudgedProject struct {
	Name               string `json:"name"`
	Verdict            string `json:"verdict"`
	JudgedBy           string `json:"judged_by"`
	GateFrom           string `json:"gate_from"`
	CommitSHA          string `json:"commit_sha"`
	Branch             string `json:"branch"`
	FindingsCount      int    `json:"findings_count"`
	AnalysisIncomplete bool   `json:"analysis_incomplete"`
	NotJudged          string `json:"not_judged"`
	Rulings            []struct {
		Subtype string `json:"subtype"`
		State   string `json:"state"`
		Passed  bool   `json:"passed"`
		Detail  string `json:"detail"`
	} `json:"rulings"`
	Notes []struct {
		Code string `json:"code"`
		Text string `json:"text"`
	} `json:"notes"`
	Newness struct {
		NewFindings      int `json:"new_findings"`
		AcceptedFindings int `json:"accepted_findings"`
	} `json:"newness"`
}

func (p jwsJudgedProject) noteCodes() []string {
	codes := []string{}
	for _, n := range p.Notes {
		codes = append(codes, n.Code)
	}
	return codes
}

func (p jwsJudgedProject) ruling(subtype string) (state, detail string) {
	for _, r := range p.Rulings {
		if r.Subtype == subtype {
			return r.State, r.Detail
		}
	}
	return "", ""
}

type jwsInvocation struct {
	project string
	commit  string
	branch  string
	server  string
	token   string
	text    bool
	extra   []string
}

type jwsOutcome struct {
	exit   int
	stdout string
	stderr string
	said   jwsJudgedProject
}

type jwsStoredRun struct {
	ID            string `json:"id"`
	CommitSHA     string `json:"commit_sha"`
	Branch        string `json:"branch"`
	Verdict       string `json:"verdict_outcome"`
	NewFindings   int    `json:"new_findings"`
	ExistingFound int    `json:"existing_findings"`
	Absolute      bool   `json:"absolute"`
}

type jwsScene struct {
	server     *tokensServer
	admin      caller
	adminToken string
	workspace  string
	product    string
	original   []byte
}

func jwsPrepareWorkspace(t *testing.T) string {
	t.Helper()
	workspace := copiedExample(t)
	require.NoError(t, os.RemoveAll(filepath.Join(workspace, ".gavel", "baseline")))
	return workspace
}

func (sc *jwsScene) declare(t *testing.T, d jwsDeclaration) {
	t.Helper()
	path := filepath.Join(sc.workspace, ".gavel", "gavel.yaml")
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte(d.render()), 0o644))
	t.Cleanup(func() { require.NoError(t, os.WriteFile(path, before, 0o644)) })
}

func (sc *jwsScene) declareProjects(t *testing.T, names ...string) {
	t.Helper()
	d := jwsDeclaration{}
	for _, name := range names {
		d.projects = append(d.projects, jwsProjectDeclared{name: name})
	}
	sc.declare(t, d)
}

func (sc *jwsScene) rewriteProduct(t *testing.T, mutate func(string) string) {
	t.Helper()
	require.NoError(t, os.WriteFile(sc.product, []byte(mutate(string(sc.original))), 0o644))
	t.Cleanup(func() { require.NoError(t, os.WriteFile(sc.product, sc.original, 0o644)) })
}

func (sc *jwsScene) appendToProduct(t *testing.T, text string) {
	t.Helper()
	sc.rewriteProduct(t, func(original string) string { return original + text })
}

func jwsWarningFunction(name string) string {
	return "\nfunc " + name + "() {}\n"
}

func jwsErrorFunction(name string) string {
	return "\nfunc " + name + "() {\n\tNewProduct(1, \"n\", \"d\", order.Money{})\n}\n"
}

func jwsBrokenBuild() string {
	return "\nfunc broken( {\n"
}

func (sc *jwsScene) invocation(project, commit string) jwsInvocation {
	return jwsInvocation{project: project, commit: commit, branch: "main", server: sc.server.url, token: sc.adminToken}
}

func (sc *jwsScene) judge(t *testing.T, inv jwsInvocation) jwsOutcome {
	t.Helper()
	args := []string{"judge", "--project=" + inv.project, "--commit=" + inv.commit}
	if inv.branch != "" {
		args = append(args, "--branch="+inv.branch)
	}
	if inv.server != "" {
		args = append(args, "--server="+inv.server)
	}
	if inv.token != "" {
		args = append(args, "--token="+inv.token)
	}
	if !inv.text {
		args = append(args, "--json")
	}
	args = append(args, inv.extra...)
	stdout, stderr, exit := runGavel(t, sc.workspace, args...)
	out := jwsOutcome{exit: exit, stdout: stdout, stderr: stderr}
	if !inv.text && strings.TrimSpace(stdout) != "" {
		var parsed struct {
			Projects []jwsJudgedProject `json:"projects"`
		}
		require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout: %s\nstderr: %s", stdout, stderr)
		require.Len(t, parsed.Projects, 1, "stdout: %s", stdout)
		out.said = parsed.Projects[0]
	}
	return out
}

func (sc *jwsScene) seed(t *testing.T, project string) {
	t.Helper()
	out := sc.judge(t, sc.invocation(project, "5eed"+strings.Repeat("0", 36)))
	require.Equal(t, 0, out.exit, "seed run of %s: %s\n%s", project, out.stdout, out.stderr)
	require.Equal(t, "pass", out.said.Verdict)
}

func jwsCountGate(maxError, maxWarning int) string {
	return fmt.Sprintf(`{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":%d,"max_warning":%d,"max_note":100}}}]}`, maxError, maxWarning)
}

func (sc *jwsScene) putGate(t *testing.T, project, body string) {
	t.Helper()
	sc.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/" + project + "/quality-gate", body})
}

func (sc *jwsScene) runsOf(t *testing.T, project string) []jwsStoredRun {
	t.Helper()
	var page struct {
		Items []jwsStoredRun `json:"items"`
	}
	require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/projects/"+project+"/casefiles?limit=200")), &page))
	return page.Items
}

func (sc *jwsScene) baselineOf(t *testing.T, project string) []string {
	t.Helper()
	var baseline struct {
		Fingerprints []string `json:"fingerprints"`
	}
	require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/projects/"+project+"/baseline")), &baseline))
	return baseline.Fingerprints
}

func (sc *jwsScene) projectOnServer(t *testing.T, project string) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/projects/"+project)), &fields))
	return fields
}

type jwsSeen struct {
	method string
	path   string
	auth   string
	body   string
}

type jwsProxy struct {
	URL       string
	backend   string
	mu        sync.Mutex
	seen      []jwsSeen
	intercept func(r *http.Request, body []byte) (int, []byte, bool)
	rewrite   func(r *http.Request, status int, body []byte) []byte
}

func jwsStartProxy(t *testing.T, backend string) *jwsProxy {
	t.Helper()
	p := &jwsProxy{backend: backend}
	srv := httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(srv.Close)
	p.URL = srv.URL
	return p
}

func (p *jwsProxy) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	p.seen = append(p.seen, jwsSeen{method: r.Method, path: r.URL.RequestURI(), auth: r.Header.Get("Authorization"), body: string(body)})
	intercept := p.intercept
	rewrite := p.rewrite
	p.mu.Unlock()
	if intercept != nil {
		if status, answer, done := intercept(r, body); done {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write(answer)
			return
		}
	}
	forward, err := http.NewRequest(r.Method, p.backend+r.URL.RequestURI(), bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	for key, values := range r.Header {
		if key == "Accept-Encoding" {
			continue
		}
		for _, v := range values {
			forward.Header.Add(key, v)
		}
	}
	resp, err := http.DefaultClient.Do(forward)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(resp.Body)
	if rewrite != nil {
		answer = rewrite(r, resp.StatusCode, answer)
	}
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(answer)
}

func (p *jwsProxy) requests() []jwsSeen {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]jwsSeen(nil), p.seen...)
}

func (p *jwsProxy) forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seen = nil
}

func jwsStartScene(t *testing.T) *jwsScene {
	t.Helper()
	server := startTokensServer(t)
	server.admin = adminSession(t, server.url)
	sc := &jwsScene{server: server, admin: server.asSession(server.admin), workspace: jwsPrepareWorkspace(t)}
	sc.adminToken = server.mint(t, sc.admin, []string{"ingest", "project_sync"}, 0).Token
	sc.product = filepath.Join(sc.workspace, "internal", "domain", "product", "product.go")
	original, err := os.ReadFile(sc.product)
	require.NoError(t, err)
	sc.original = original
	return sc
}

func (sc *jwsScene) runFor(t *testing.T, project, commit string) jwsStoredRun {
	t.Helper()
	var found []jwsStoredRun
	for _, run := range sc.runsOf(t, project) {
		if run.CommitSHA == commit {
			found = append(found, run)
		}
	}
	require.Len(t, found, 1, "the runs of %s for commit %s", project, commit)
	return found[0]
}

func (sc *jwsScene) restoreProduct(t *testing.T) {
	t.Helper()
	require.NoError(t, os.WriteFile(sc.product, sc.original, 0o644))
}

func jwsArchitectureGate() string {
	return `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":100,"max_warning":100,"max_note":100}}},{"subtype":"architecture","strategy":{"type":"max_violations","max_violations":{"max":0}}}]}`
}

func jwsTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		tree[relative] = string(data)
		return nil
	})
	if os.IsNotExist(err) {
		return tree
	}
	require.NoError(t, err)
	return tree
}

func jwsGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=jws", "GIT_AUTHOR_EMAIL=jws@example.test",
		"GIT_COMMITTER_NAME=jws", "GIT_COMMITTER_EMAIL=jws@example.test")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
	return strings.TrimSpace(string(out))
}

func jwsClosedURL(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("http://127.0.0.1:%d", freePort(t))
}

func jwsSorted(values []string) []string {
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	return sorted
}

func jwsOnlyPass(rewritten string) func(*http.Request, int, []byte) []byte {
	return func(r *http.Request, status int, body []byte) []byte {
		if !strings.HasSuffix(r.URL.Path, "/finalize") || status != http.StatusOK {
			return body
		}
		var answer map[string]any
		if err := json.Unmarshal(body, &answer); err != nil {
			return body
		}
		answer["verdict"].(map[string]any)["outcome"] = rewritten
		changed, err := json.Marshal(answer)
		if err != nil {
			return body
		}
		return changed
	}
}

func (sc *jwsScene) judgeAs(t *testing.T, token, project, commit string) jwsOutcome {
	t.Helper()
	inv := sc.invocation(project, commit)
	inv.token = token
	return sc.judge(t, inv)
}

func (sc *jwsScene) personToken(t *testing.T, role string) (person, string) {
	t.Helper()
	owner := sc.server.newPerson(t, role)
	return owner, sc.server.mint(t, sc.server.asSession(owner.Session), []string{"ingest"}, 0).Token
}

func TestServer_JudgeWithServerPromises(t *testing.T) {
	sc := jwsStartScene(t)

	t.Run("judge-with-server-01 and judge-with-server-02 and judge-with-server-03", func(t *testing.T) {
		sc.declare(t, jwsDeclaration{projects: []jwsProjectDeclared{{name: "jws-01", gate: jwsYamlGate(100, 100)}}})
		sc.seed(t, "jws-01")
		sc.appendToProduct(t, jwsWarningFunction("Added"))

		control := sc.invocation("jws-01", jwsSecondCommit)
		control.branch = "feature"
		passing := sc.judge(t, control)
		require.Equal(t, 0, passing.exit, "the server gate allows the new warning: %s", passing.stderr)
		require.Equal(t, "pass", passing.said.Verdict)
		require.Equal(t, 1, passing.said.Newness.NewFindings)

		sc.putGate(t, "jws-01", jwsCountGate(0, 0))
		text := sc.invocation("jws-01", jwsThirdCommit)
		text.text = true
		printed := sc.judge(t, text)
		assert.Equal(t, 1, printed.exit, printed.stderr)
		assert.Contains(t, printed.stdout, "VERDICT: FAIL")
		assert.NotContains(t, printed.stdout, "VERDICT: PASS")

		said := sc.judge(t, sc.invocation("jws-01", jwsThirdCommit))
		assert.Equal(t, 1, said.exit, said.stderr)
		assert.Equal(t, "fail", said.said.Verdict)
		assert.Equal(t, "server", said.said.JudgedBy)
		assert.Equal(t, "server", said.said.GateFrom)
		assert.Equal(t, 1, said.said.Newness.NewFindings)
		assert.Equal(t, 9, said.said.Newness.AcceptedFindings)

		var stored struct {
			Verdict string `json:"verdict_outcome"`
			Rulings []struct {
				Subtype string `json:"subtype"`
				State   string `json:"state"`
				Passed  bool   `json:"passed"`
				Detail  string `json:"detail"`
			} `json:"rulings"`
		}
		run := sc.runFor(t, "jws-01", jwsThirdCommit)
		require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/casefiles/"+run.ID)), &stored))
		assert.Equal(t, "fail", stored.Verdict)
		require.Len(t, stored.Rulings, len(said.said.Rulings))
		for index, ruling := range stored.Rulings {
			assert.Equal(t, ruling.Subtype, said.said.Rulings[index].Subtype)
			assert.Equal(t, ruling.State, said.said.Rulings[index].State)
			assert.Equal(t, ruling.Passed, said.said.Rulings[index].Passed)
			assert.Equal(t, ruling.Detail, said.said.Rulings[index].Detail)
		}
		state, detail := said.said.ruling("code_quality")
		assert.Equal(t, "failed", state)
		assert.Equal(t, "1 warning (max 0)", detail)
	})

	t.Run("judge-with-server-04", func(t *testing.T) {
		sc.declare(t, jwsDeclaration{projects: []jwsProjectDeclared{{name: "jws-04"}}})
		t.Cleanup(func() { require.NoError(t, os.RemoveAll(filepath.Join(sc.workspace, ".gavel", "baseline"))) })

		local := sc.invocation("jws-04", jwsFirstCommit)
		local.server, local.token = "", ""
		first := sc.judge(t, local)
		require.Equal(t, 0, first.exit, first.stderr)
		require.NotEmpty(t, jwsTree(t, filepath.Join(sc.workspace, ".gavel", "baseline")), "a good local baseline exists")
		local.text = true
		local.extra = []string{"--no-baseline-update"}
		again := sc.judge(t, local)
		require.Equal(t, 0, again.exit, again.stderr)
		require.Contains(t, again.stdout, "VERDICT: PASS")

		dead := jwsClosedURL(t)
		for _, asText := range []bool{true, false} {
			inv := sc.invocation("jws-04", jwsSecondCommit)
			inv.server = dead
			inv.text = asText
			out := sc.judge(t, inv)
			assert.Equal(t, 1, out.exit, "text=%v: %s", asText, out.stderr)
			assert.NotContains(t, strings.ToUpper(out.stdout), "PASS")
			assert.Contains(t, out.stderr, "could not be read")
			assert.Contains(t, out.stderr, dead)
		}
	})

	t.Run("judge-with-server-07", func(t *testing.T) {
		sc.declareProjects(t, "jws-07")
		proxy := jwsStartProxy(t, sc.server.url)

		through := sc.invocation("jws-07", jwsFirstCommit)
		through.server = proxy.URL
		plain := sc.judge(t, through)
		require.Equal(t, 0, plain.exit, plain.stderr)
		require.Equal(t, "pass", plain.said.Verdict)

		for _, outcome := range []string{"warning", ""} {
			proxy.rewrite = jwsOnlyPass(outcome)
			inv := sc.invocation("jws-07", jwsSecondCommit)
			inv.server = proxy.URL
			out := sc.judge(t, inv)
			assert.Equal(t, 1, out.exit, "outcome %q: %s", outcome, out.stderr)
			assert.Equal(t, "fail", out.said.Verdict, "outcome %q", outcome)
			assert.NotEmpty(t, out.said.NotJudged, "outcome %q", outcome)
			assert.NotContains(t, strings.ToUpper(out.stdout), `"VERDICT": "PASS"`)
		}
	})

	t.Run("judge-with-server-08", func(t *testing.T) {
		sc.declare(t, jwsDeclaration{projects: []jwsProjectDeclared{{name: "jws-08"}}})
		sc.seed(t, "jws-08")
		sc.putGate(t, "jws-08", jwsArchitectureGate())

		without := sc.judge(t, sc.invocation("jws-08", jwsSecondCommit))
		assert.Equal(t, 1, without.exit, without.stderr)
		assert.Equal(t, "fail", without.said.Verdict)
		state, detail := without.said.ruling("architecture")
		assert.Equal(t, "failed", state)
		assert.Contains(t, detail, "no architecture evidence was submitted")

		sc.declare(t, jwsDeclaration{projects: []jwsProjectDeclared{{name: "jws-08", tooling: "golangci-lint, archtest"}}})
		with := sc.judge(t, sc.invocation("jws-08", jwsThirdCommit))
		assert.Equal(t, 0, with.exit, with.stderr)
		state, detail = with.said.ruling("architecture")
		assert.Equal(t, "passed", state, detail)
	})

	t.Run("judge-with-server-09", func(t *testing.T) {
		sc.declareProjects(t, "jws-09")
		sc.seed(t, "jws-09")

		judged := sc.judge(t, sc.invocation("jws-09", jwsSecondCommit))
		require.Equal(t, 0, judged.exit, judged.stderr)
		require.Equal(t, "server", judged.said.GateFrom)
		require.NotContains(t, judged.said.noteCodes(), "no_quality_gate")

		sc.putGate(t, "jws-09", `{"rules":[]}`)
		emptied := sc.judge(t, sc.invocation("jws-09", jwsThirdCommit))
		assert.Equal(t, 0, emptied.exit, emptied.stderr)
		assert.Equal(t, "pass", emptied.said.Verdict)
		assert.Equal(t, "none", emptied.said.GateFrom)
		assert.Contains(t, emptied.said.noteCodes(), "no_quality_gate")
		text := sc.invocation("jws-09", jwsThirdCommit)
		text.text = true
		printed := sc.judge(t, text)
		assert.Equal(t, 0, printed.exit, printed.stderr)
		assert.Contains(t, printed.stdout, "without a quality gate")
	})

	t.Run("judge-with-server-10", func(t *testing.T) {
		sc.declareProjects(t, "jws-10")
		sc.seed(t, "jws-10")
		sc.declare(t, jwsDeclaration{defaultBranch: "my-branch", projects: []jwsProjectDeclared{{name: "jws-10"}}})
		before := sc.baselineOf(t, "jws-10")
		require.Len(t, before, 9)
		sc.appendToProduct(t, jwsWarningFunction("OnlyHere"))

		for _, commit := range []string{jwsSecondCommit, jwsThirdCommit} {
			inv := sc.invocation("jws-10", commit)
			inv.branch = "my-branch"
			out := sc.judge(t, inv)
			assert.Equal(t, 0, out.exit, out.stderr)
			assert.Equal(t, 1, out.said.Newness.NewFindings, commit)
			assert.Equal(t, 9, out.said.Newness.AcceptedFindings, commit)
		}
		assert.Equal(t, before, sc.baselineOf(t, "jws-10"))
	})

	t.Run("judge-with-server-11", func(t *testing.T) {
		sc.declareProjects(t, "jws-11")
		sc.seed(t, "jws-11")
		sc.putGate(t, "jws-11", jwsCountGate(100, 5))
		before := sc.baselineOf(t, "jws-11")
		sc.appendToProduct(t, jwsWarningFunction("OnBranch"))

		first := sc.invocation("jws-11", jwsSecondCommit)
		first.branch = "br1"
		one := sc.judge(t, first)
		assert.Equal(t, 0, one.exit, one.stderr)
		assert.Equal(t, "pass", one.said.Verdict)
		assert.Equal(t, 1, one.said.Newness.NewFindings)
		assert.Equal(t, before, sc.baselineOf(t, "jws-11"))

		second := sc.invocation("jws-11", jwsThirdCommit)
		second.branch = "br2"
		two := sc.judge(t, second)
		assert.Equal(t, 1, two.said.Newness.NewFindings)
		assert.Equal(t, 9, two.said.Newness.AcceptedFindings)
		assert.Equal(t, before, sc.baselineOf(t, "jws-11"))
	})

	t.Run("judge-with-server-12", func(t *testing.T) {
		sc.declareProjects(t, "jws-12")
		sc.seed(t, "jws-12")
		before := sc.baselineOf(t, "jws-12")
		require.Len(t, before, 9)
		sc.appendToProduct(t, jwsBrokenBuild())

		broken := sc.judge(t, sc.invocation("jws-12", jwsSecondCommit))
		assert.Equal(t, 1, broken.exit)
		assert.Equal(t, "fail", broken.said.Verdict)
		assert.True(t, broken.said.AnalysisIncomplete)
		assert.Equal(t, before, sc.baselineOf(t, "jws-12"))

		sc.restoreProduct(t)
		repaired := sc.judge(t, sc.invocation("jws-12", jwsThirdCommit))
		assert.Equal(t, 0, repaired.exit, repaired.stderr)
		assert.Equal(t, 9, repaired.said.Newness.AcceptedFindings)
		assert.Equal(t, 0, repaired.said.Newness.NewFindings)
	})

	t.Run("judge-with-server-13", func(t *testing.T) {
		sc.declareProjects(t, "jws-13")
		sc.appendToProduct(t, jwsWarningFunction("Brief"))
		first := sc.judge(t, sc.invocation("jws-13", jwsFirstCommit))
		require.Equal(t, 0, first.exit, first.stderr)
		withFinding := sc.baselineOf(t, "jws-13")
		require.Len(t, withFinding, 10)

		sc.restoreProduct(t)
		fixed := sc.judge(t, sc.invocation("jws-13", jwsSecondCommit))
		require.Equal(t, 0, fixed.exit, fixed.stderr)
		afterFix := sc.baselineOf(t, "jws-13")
		require.Len(t, afterFix, 9)

		sc.appendToProduct(t, jwsWarningFunction("Brief"))
		again := sc.judge(t, sc.invocation("jws-13", jwsFirstCommit))
		assert.Equal(t, 0, again.exit, again.stderr)
		assert.Equal(t, afterFix, sc.baselineOf(t, "jws-13"))

		back := sc.judge(t, sc.invocation("jws-13", jwsThirdCommit))
		assert.Equal(t, 1, back.said.Newness.NewFindings)
		assert.Equal(t, 9, back.said.Newness.AcceptedFindings)
	})

	t.Run("judge-with-server-14", func(t *testing.T) {
		sc.declareProjects(t, "jws-14")
		sc.seed(t, "jws-14")
		before := sc.baselineOf(t, "jws-14")
		sc.appendToProduct(t, jwsWarningFunction("Absolutely"))

		absolute := sc.invocation("jws-14", jwsSecondCommit)
		absolute.extra = []string{"--absolute"}
		all := sc.judge(t, absolute)
		assert.Equal(t, 0, all.exit, all.stderr)
		assert.Equal(t, "pass", all.said.Verdict)
		assert.Equal(t, before, sc.baselineOf(t, "jws-14"))

		normal := sc.judge(t, sc.invocation("jws-14", jwsSecondCommit))
		assert.Equal(t, 0, normal.exit, normal.stderr)
		assert.Equal(t, 1, normal.said.Newness.NewFindings)
		assert.Len(t, sc.baselineOf(t, "jws-14"), 10, "a normal run does move the baseline")
	})

	t.Run("judge-with-server-15", func(t *testing.T) {
		sc.declareProjects(t, "jws-15")
		sc.seed(t, "jws-15")
		sc.putGate(t, "jws-15", jwsCountGate(0, 0))
		before := sc.projectOnServer(t, "jws-15")["quality_gate_rules"]

		sc.declare(t, jwsDeclaration{projects: []jwsProjectDeclared{{name: "jws-15", gate: jwsYamlGate(50, 50)}}})
		out := sc.judge(t, sc.invocation("jws-15", jwsSecondCommit))
		require.Equal(t, 0, out.exit, out.stderr)
		require.Equal(t, "server", out.said.GateFrom)

		after := sc.projectOnServer(t, "jws-15")["quality_gate_rules"]
		assert.JSONEq(t, string(before), string(after))
		assert.Contains(t, string(after), `"max_error":0`)
	})

	t.Run("judge-with-server-16", func(t *testing.T) {
		sc.declareProjects(t, "jws-16")
		sc.seed(t, "jws-16")
		owner, token := sc.personToken(t, "maintainer")

		allowed := sc.judgeAs(t, token, "jws-16", jwsSecondCommit)
		require.Equal(t, 0, allowed.exit, allowed.stderr)
		runsBefore := len(sc.runsOf(t, "jws-16"))
		require.Equal(t, 2, runsBefore)

		sc.admin.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + owner.ID, `{"role":"viewer"}`})
		refused := sc.judgeAs(t, token, "jws-16", jwsThirdCommit)
		assert.Equal(t, 1, refused.exit)
		assert.Equal(t, "fail", refused.said.Verdict)
		assert.Contains(t, refused.said.NotJudged, "role of its owner")
		assert.Len(t, sc.runsOf(t, "jws-16"), runsBefore)
	})

	t.Run("judge-with-server-17", func(t *testing.T) {
		sc.declareProjects(t, "jws-17")
		_, token := sc.personToken(t, "maintainer")
		sc.admin.expect(t, http.StatusNotFound, get("/projects/jws-17"))

		refused := sc.judgeAs(t, token, "jws-17", jwsFirstCommit)
		assert.Equal(t, 1, refused.exit)
		assert.Equal(t, "fail", refused.said.Verdict)
		assert.Contains(t, refused.said.NotJudged, "project_sync")
		sc.admin.expect(t, http.StatusNotFound, get("/projects/jws-17"))

		created := sc.judgeAs(t, sc.adminToken, "jws-17", jwsFirstCommit)
		assert.Equal(t, 0, created.exit, created.stderr)
		sc.admin.expect(t, http.StatusOK, get("/projects/jws-17"))
	})

	t.Run("judge-with-server-18", func(t *testing.T) {
		sc.declareProjects(t, "jws-18")
		sc.seed(t, "jws-18")
		runsBefore := len(sc.runsOf(t, "jws-18"))
		require.Equal(t, 1, runsBefore)

		sc.declare(t, jwsDeclaration{space: "jws-other-space", projects: []jwsProjectDeclared{{name: "jws-18"}}})
		out := sc.judge(t, sc.invocation("jws-18", jwsSecondCommit))
		assert.Equal(t, 1, out.exit)
		assert.Equal(t, "fail", out.said.Verdict)
		assert.Contains(t, out.said.NotJudged, jwsSpace)
		assert.Len(t, sc.runsOf(t, "jws-18"), runsBefore)
		sc.admin.expect(t, http.StatusNotFound, get("/gavelspaces/jws-other-space"))
	})

	t.Run("judge-with-server-19", func(t *testing.T) {
		outside := t.TempDir()
		secretFile := filepath.Join(outside, "secret.txt")
		secretDirFile := filepath.Join(outside, "folder", "inner.go")
		beside := filepath.Join(sc.workspace, "..", "jws-outside.txt")
		require.NoError(t, os.MkdirAll(filepath.Dir(secretDirFile), 0o755))
		require.NoError(t, os.WriteFile(secretFile, []byte("JWS-SECRET-OF-A-LINKED-FILE"), 0o644))
		require.NoError(t, os.WriteFile(secretDirFile, []byte("JWS-SECRET-OF-A-LINKED-FOLDER"), 0o644))
		require.NoError(t, os.WriteFile(beside, []byte("JWS-SECRET-BESIDE-THE-WORKSPACE"), 0o644))
		t.Cleanup(func() { require.NoError(t, os.Remove(beside)) })

		packageDir := filepath.Join(sc.workspace, "internal", "domain", "product")
		require.NoError(t, os.Symlink(secretFile, filepath.Join(packageDir, "link.txt")))
		require.NoError(t, os.Symlink(filepath.Dir(secretDirFile), filepath.Join(packageDir, "folder")))
		t.Cleanup(func() {
			require.NoError(t, os.Remove(filepath.Join(packageDir, "link.txt")))
			require.NoError(t, os.Remove(filepath.Join(packageDir, "folder")))
		})
		toolsDir := filepath.Join(sc.workspace, "tools")
		require.NoError(t, os.MkdirAll(toolsDir, 0o755))
		t.Cleanup(func() { require.NoError(t, os.RemoveAll(toolsDir)) })
		require.NoError(t, os.WriteFile(filepath.Join(toolsDir, "BUILD.bazel"), nil, 0o644))
		aspect := filepath.Join(toolsDir, "reporter.bzl")
		writeAspect := func(paths ...string) {
			quoted := make([]string, 0, len(paths))
			for _, path := range paths {
				quoted = append(quoted, fmt.Sprintf("%q", path))
			}
			require.NoError(t, os.WriteFile(aspect, []byte(fmt.Sprintf(`PATHS = [%s]

def _result(path):
    return {"ruleId": "jws/rule", "level": "error", "message": {"text": "finding in " + path}, "locations": [{"physicalLocation": {"artifactLocation": {"uri": path}, "region": {"startLine": 1}}}]}

def _impl(target, ctx):
    if ctx.rule.kind != "go_library" or ctx.label.package != "internal/domain/product":
        return []
    out = ctx.actions.declare_file(ctx.label.name + ".jws.sarif")
    ctx.actions.write(out, json.encode({"version": "2.1.0", "$schema": "https://json.schemastore.org/sarif-2.1.0.json", "runs": [{"tool": {"driver": {"name": "jws"}}, "results": [_result(p) for p in PATHS]}]}))
    return [OutputGroupInfo(gavel_submissions = depset([out]))]

reporter = aspect(implementation = _impl, attr_aspects = [])
`, strings.Join(quoted, ", "))), 0o644))
		}
		bridge := "      bridges:\n        - name: jws\n          aspect: //tools:reporter.bzl%reporter\n          sarif_suffix: .jws.sarif\n"
		sc.declare(t, jwsDeclaration{projects: []jwsProjectDeclared{{name: "jws-19", bridges: bridge}}})
		proxy := jwsStartProxy(t, sc.server.url)
		bodiesSent := func() string {
			var all strings.Builder
			for _, request := range proxy.requests() {
				all.WriteString(request.path + "\n" + request.body + "\n")
			}
			return all.String()
		}
		secrets := []string{"JWS-SECRET-OF-A-LINKED-FILE", "JWS-SECRET-OF-A-LINKED-FOLDER", "JWS-SECRET-BESIDE-THE-WORKSPACE"}

		writeAspect("internal/domain/product/product.go", "internal/domain/product/link.txt", "internal/domain/product/folder/inner.go")
		inv := sc.invocation("jws-19", jwsFirstCommit)
		inv.server = proxy.URL
		linked := sc.judge(t, inv)
		require.Equal(t, 0, linked.exit, linked.stdout+linked.stderr)
		assert.Equal(t, 12, linked.said.FindingsCount, "9 of golangci-lint and 3 of the bridge")
		sent := bodiesSent()
		assert.Contains(t, sent, "package product", "the content of a file of the workspace is sent")
		for _, secret := range secrets {
			assert.NotContains(t, sent, secret)
		}
		run := sc.runFor(t, "jws-19", jwsFirstCommit)
		status, _ := sc.admin.send(t, get("/casefiles/"+run.ID+"/source?path=internal/domain/product/product.go"))
		assert.Equal(t, http.StatusOK, status)
		for _, linkedPath := range []string{"internal/domain/product/link.txt", "internal/domain/product/folder/inner.go"} {
			status, body := sc.admin.send(t, get("/casefiles/"+run.ID+"/source?path="+linkedPath))
			assert.Equal(t, http.StatusNotFound, status, linkedPath)
			assert.NotContains(t, string(body), "JWS-SECRET")
		}

		proxy.forget()
		writeAspect("../jws-outside.txt")
		second := sc.invocation("jws-19", jwsSecondCommit)
		second.server = proxy.URL
		outer := sc.judge(t, second)
		assert.Equal(t, 1, outer.exit, outer.stdout+outer.stderr)
		for _, secret := range secrets {
			assert.NotContains(t, bodiesSent(), secret)
		}
		assert.NotEmpty(t, proxy.requests(), "the run did talk to the server")
	})

	t.Run("judge-with-server-20", func(t *testing.T) {
		sc.declare(t, jwsDeclaration{serverURL: sc.server.url, serverToken: sc.adminToken, projects: []jwsProjectDeclared{{name: "jws-20"}}})
		other := jwsStartProxy(t, sc.server.url)

		inv := sc.invocation("jws-20", jwsFirstCommit)
		inv.server, inv.token = other.URL, ""
		strange := sc.judge(t, inv)
		assert.NotEqual(t, 0, strange.exit, "without a token the server refuses")
		require.NotEmpty(t, other.requests(), "the command did ask the other server")
		for _, request := range other.requests() {
			assert.Empty(t, request.auth, "%s %s", request.method, request.path)
		}

		named := jwsStartProxy(t, sc.server.url)
		sc.declare(t, jwsDeclaration{serverURL: named.URL, serverToken: sc.adminToken, projects: []jwsProjectDeclared{{name: "jws-20"}}})
		own := sc.invocation("jws-20", jwsSecondCommit)
		own.server, own.token = "", ""
		trusted := sc.judge(t, own)
		require.Equal(t, 0, trusted.exit, trusted.stderr)
		require.NotEmpty(t, named.requests())
		for _, request := range named.requests() {
			assert.Equal(t, "Bearer "+sc.adminToken, request.auth, "%s %s", request.method, request.path)
		}
	})

	t.Run("judge-with-server-21", func(t *testing.T) {
		const secret = "secret123tok"
		sc.declareProjects(t, "jws-21")
		sc.seed(t, "jws-21")
		refusing := jwsStartProxy(t, sc.server.url)
		refusing.intercept = func(r *http.Request, body []byte) (int, []byte, bool) {
			return http.StatusForbidden, []byte(`{"title":"Forbidden","status":403,"detail":"no"}`), true
		}
		scenarios := []struct {
			name   string
			server string
			token  string
			extra  []string
			exit   int
		}{
			{"a server that does not know the token", sc.server.url, secret, nil, 1},
			{"a server that is stopped", jwsClosedURL(t), secret, nil, 1},
			{"a server that refuses everything", refusing.URL, secret, nil, 1},
			{"verbose against a server that does not know it", sc.server.url, secret, []string{"--verbose"}, 1},
			{"verbose against a stopped server", jwsClosedURL(t), secret, []string{"--verbose"}, 1},
			{"the right token and verbose", sc.server.url, sc.adminToken, []string{"--verbose"}, 0},
		}
		for index, scenario := range scenarios {
			inv := sc.invocation("jws-21", fmt.Sprintf("%040d", index+1))
			inv.server, inv.token, inv.extra = scenario.server, scenario.token, scenario.extra
			out := sc.judge(t, inv)
			assert.Equal(t, scenario.exit, out.exit, "%s: %s", scenario.name, out.stderr)
			assert.NotContains(t, out.stdout+out.stderr, scenario.token, scenario.name)
			assert.NotContains(t, out.stdout+out.stderr, secret, scenario.name)
			if scenario.exit == 1 {
				assert.NotEmpty(t, out.stdout+out.stderr, scenario.name)
			}
		}
		help, helpErr, helpExit := runGavel(t, sc.workspace, "judge", "--help", "--token="+secret)
		assert.Equal(t, 0, helpExit)
		assert.NotEmpty(t, help+helpErr)
		assert.NotContains(t, help+helpErr, secret)
	})

	t.Run("judge-with-server-21 an answer that repeats the token it received never makes the token appear", func(t *testing.T) {
		sc.declareProjects(t, "jws-21")
		sc.seed(t, "jws-21")
		token := sc.adminToken
		echoing := func(status int, suffix, method string) func(r *http.Request, body []byte) (int, []byte, bool) {
			return func(r *http.Request, _ []byte) (int, []byte, bool) {
				if !strings.HasSuffix(r.URL.Path, suffix) || r.Method != method {
					return 0, nil, false
				}
				said := r.Header.Get("Authorization")
				return status, []byte(fmt.Sprintf(`{"title":"refused","status":%d,"detail":"I received %s","branch":"%s","commit_sha":"%s"}`, status, said, said, said)), true
			}
		}
		operations := []struct{ name, suffix, method string }{
			{"find the project", "/projects/jws-21", http.MethodGet},
			{"fetch the baseline", "/baseline", http.MethodGet},
			{"open the case file", "/casefiles", http.MethodPost},
			{"send the evidence", "/evidence", http.MethodPost},
			{"finalize", "/finalize", http.MethodPost},
		}
		spoke := false
		for _, operation := range operations {
			for _, status := range []int{http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusInternalServerError} {
				proxy := jwsStartProxy(t, sc.server.url)
				proxy.intercept = echoing(status, operation.suffix, operation.method)
				inv := sc.invocation("jws-21", fmt.Sprintf("%040d", 100+status))
				inv.server = proxy.URL
				inv.extra = []string{"--verbose"}

				out := sc.judge(t, inv)

				label := fmt.Sprintf("%s answered %d", operation.name, status)
				assert.NotContains(t, out.stdout+out.stderr, token, label)
				stored, err := os.ReadFile(filepath.Join(sc.workspace, ".gavel", "results", "jws-21", "verdict.json"))
				if err == nil {
					assert.NotContains(t, string(stored), token, label)
				}
				spoke = spoke || strings.Contains(out.stdout+out.stderr, "I received")
			}
		}
		assert.True(t, spoke, "the rest of what the server said must still be shown")

		repeating := jwsStartProxy(t, sc.server.url)
		repeating.rewrite = func(r *http.Request, _ int, body []byte) []byte {
			text := string(body)
			said := r.Header.Get("Authorization")
			for _, field := range []string{"detail", "title", "branch", "commit_sha", "message", "default_branch"} {
				text = strings.ReplaceAll(text, `"`+field+`":"`, `"`+field+`":"`+said+` `)
			}
			return []byte(text)
		}
		inv := sc.invocation("jws-21", fmt.Sprintf("%040d", 777))
		inv.server = repeating.URL
		inv.extra = []string{"--verbose"}
		repeated := sc.judge(t, inv)
		assert.NotContains(t, repeated.stdout+repeated.stderr, token)
		stored, err := os.ReadFile(filepath.Join(sc.workspace, ".gavel", "results", "jws-21", "verdict.json"))
		require.NoError(t, err)
		assert.NotContains(t, string(stored), token)

		trends, trendsErr, _ := runGavel(t, sc.workspace, "trends", "--project=jws-21", "--server="+repeating.URL, "--token="+token, "--verbose")
		assert.NotContains(t, trends+trendsErr, token)
	})

	t.Run("judge-with-server-22", func(t *testing.T) {
		sc.declareProjects(t, "jws-22")
		sc.seed(t, "jws-22")
		sc.putGate(t, "jws-22", jwsCountGate(0, 0))
		sc.appendToProduct(t, jwsWarningFunction("Unsent"))
		runsBefore := len(sc.runsOf(t, "jws-22"))

		inv := sc.invocation("jws-22", jwsSecondCommit)
		inv.extra = []string{"--no-baseline-update"}
		out := sc.judge(t, inv)
		assert.Equal(t, 1, out.exit, out.stderr)
		assert.Equal(t, "local", out.said.JudgedBy)
		assert.Equal(t, "server", out.said.GateFrom)
		assert.Equal(t, "fail", out.said.Verdict)
		assert.Equal(t, 1, out.said.Newness.NewFindings)
		assert.Len(t, sc.runsOf(t, "jws-22"), runsBefore)

		sent := sc.judge(t, sc.invocation("jws-22", jwsSecondCommit))
		assert.Equal(t, "server", sent.said.JudgedBy)
		assert.Len(t, sc.runsOf(t, "jws-22"), runsBefore+1)
	})

	t.Run("judge-with-server-23", func(t *testing.T) {
		sc.declareProjects(t, "jws-23")
		sc.seed(t, "jws-23")
		sc.appendToProduct(t, jwsWarningFunction("Imagined"))
		runsBefore := len(sc.runsOf(t, "jws-23"))
		gavelDir := filepath.Join(sc.workspace, ".gavel")
		filesBefore := jwsTree(t, gavelDir)

		inv := sc.invocation("jws-23", jwsSecondCommit)
		inv.extra = []string{"--dry-run"}
		out := sc.judge(t, inv)
		assert.Equal(t, 0, out.exit, out.stderr)
		assert.Equal(t, 1, out.said.Newness.NewFindings, "the run did analyse")
		assert.Len(t, sc.runsOf(t, "jws-23"), runsBefore)
		assert.Equal(t, filesBefore, jwsTree(t, gavelDir))

		real := sc.judge(t, sc.invocation("jws-23", jwsSecondCommit))
		assert.Equal(t, 0, real.exit, real.stderr)
		assert.Len(t, sc.runsOf(t, "jws-23"), runsBefore+1)
	})

	t.Run("judge-with-server-24", func(t *testing.T) {
		sc.declareProjects(t, "jws-24")
		baselineDir := filepath.Join(sc.workspace, ".gavel", "baseline")
		t.Cleanup(func() { require.NoError(t, os.RemoveAll(baselineDir)) })
		local := sc.invocation("jws-24", jwsFirstCommit)
		local.server, local.token = "", ""
		seeded := sc.judge(t, local)
		require.Equal(t, 0, seeded.exit, seeded.stderr)
		committed := jwsTree(t, baselineDir)
		require.NotEmpty(t, committed, "a local baseline exists")

		sc.rewriteProduct(t, func(original string) string {
			return strings.Replace(original, "type Product struct", "// Product is something for sale.\ntype Product struct", 1)
		})
		withServer := sc.judge(t, sc.invocation("jws-24", jwsSecondCommit))
		assert.Equal(t, 0, withServer.exit, withServer.stderr)
		assert.Equal(t, committed, jwsTree(t, baselineDir))

		local.commit = jwsThirdCommit
		without := sc.judge(t, local)
		require.Equal(t, 0, without.exit, without.stderr)
		assert.NotEqual(t, committed, jwsTree(t, baselineDir), "the same fix does rewrite the local baseline when there is no server")
	})

	t.Run("judge-with-server-25", func(t *testing.T) {
		sc.declareProjects(t, "jws-25")
		sc.seed(t, "jws-25")
		sc.putGate(t, "jws-25", jwsCountGate(0, 0))
		jwsGit(t, sc.workspace, "init", "-b", "main")
		t.Cleanup(func() { require.NoError(t, os.RemoveAll(filepath.Join(sc.workspace, ".git"))) })
		require.NoError(t, os.WriteFile(filepath.Join(sc.workspace, ".git", "info", "exclude"), []byte("bazel-*\n"), 0o644))
		jwsGit(t, sc.workspace, "add", "-A")
		jwsGit(t, sc.workspace, "commit", "-m", "base")
		head := jwsGit(t, sc.workspace, "rev-parse", "HEAD")

		onBranch := sc.invocation("jws-25", head)
		onBranch.branch = ""
		clean := sc.judge(t, onBranch)
		require.Equal(t, 0, clean.exit, clean.stderr)
		verdictBefore := sc.projectOnServer(t, "jws-25")["latest_verdict"]
		baselineBefore := sc.baselineOf(t, "jws-25")
		require.JSONEq(t, `"pass"`, string(verdictBefore))

		jwsGit(t, sc.workspace, "checkout", "--detach")
		sc.appendToProduct(t, jwsErrorFunction("Orphan"))
		jwsGit(t, sc.workspace, "add", "-A")
		jwsGit(t, sc.workspace, "commit", "-m", "orphan")
		detachedArgs := []string{"judge", "--project=jws-25", "--server=" + sc.server.url, "--token=" + sc.adminToken}
		stdout, stderr, exit := runGavel(t, sc.workspace, detachedArgs...)
		assert.Equal(t, 1, exit, stdout+stderr)
		assert.Contains(t, stderr, "no branch")
		assert.Contains(t, stderr, "--branch")
		assert.JSONEq(t, string(verdictBefore), string(sc.projectOnServer(t, "jws-25")["latest_verdict"]))
		assert.Equal(t, baselineBefore, sc.baselineOf(t, "jws-25"))

		onMain := sc.invocation("jws-25", jwsSecondCommit)
		failing := sc.judge(t, onMain)
		require.Equal(t, 1, failing.exit, failing.stderr)
		assert.JSONEq(t, `"fail"`, string(sc.projectOnServer(t, "jws-25")["latest_verdict"]), "the same run with a branch does move the verdict")
	})

	t.Run("judge-with-server-26", func(t *testing.T) {
		sc.declareProjects(t, "jws-26")
		sc.seed(t, "jws-26")
		_, token := sc.personToken(t, "maintainer")
		runsBefore := len(sc.runsOf(t, "jws-26"))

		out := sc.judgeAs(t, token, "jws-26", jwsSecondCommit)
		assert.Equal(t, 0, out.exit, out.stderr)
		assert.Equal(t, "pass", out.said.Verdict)
		assert.Equal(t, "server", out.said.JudgedBy)
		assert.Len(t, sc.runsOf(t, "jws-26"), runsBefore+1)
	})

	t.Run("judge-with-server-27", func(t *testing.T) {
		gate := "        findings:\n            max_error: 7\n            max_warning: 11\n            max_note: 13\n"
		sc.declare(t, jwsDeclaration{projects: []jwsProjectDeclared{{name: "jws-27", gate: gate}}})
		sc.admin.expect(t, http.StatusNotFound, get("/projects/jws-27"))

		out := sc.judge(t, sc.invocation("jws-27", jwsFirstCommit))
		require.Equal(t, 0, out.exit, out.stderr)
		assert.Contains(t, out.stderr, "gavel.yaml")
		assert.Contains(t, out.stderr, "quality gate")

		var stored struct {
			Rules []struct {
				Subtype  string `json:"subtype"`
				Strategy struct {
					Counts struct {
						MaxError   int `json:"max_error"`
						MaxWarning int `json:"max_warning"`
						MaxNote    int `json:"max_note"`
					} `json:"count_by_severity"`
				} `json:"strategy"`
			} `json:"quality_gate_rules"`
		}
		require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/projects/jws-27")), &stored))
		require.Len(t, stored.Rules, 1)
		assert.Equal(t, "code_quality", stored.Rules[0].Subtype)
		assert.Equal(t, 7, stored.Rules[0].Strategy.Counts.MaxError)
		assert.Equal(t, 11, stored.Rules[0].Strategy.Counts.MaxWarning)
		assert.Equal(t, 13, stored.Rules[0].Strategy.Counts.MaxNote)
	})

	t.Run("judge-with-server-28", func(t *testing.T) {
		sc.declareProjects(t, "jws-28")
		sc.seed(t, "jws-28")
		sc.putGate(t, "jws-28", jwsCountGate(0, 0))
		withPullRequest := func(commit string) jwsOutcome {
			inv := sc.invocation("jws-28", commit)
			inv.branch = "feature"
			inv.extra = []string{"--pr-number=7", "--pr-title=t"}
			return sc.judge(t, inv)
		}
		first := withPullRequest(jwsSecondCommit)
		require.Equal(t, 0, first.exit, first.stderr)
		sc.appendToProduct(t, jwsErrorFunction("Late"))
		second := withPullRequest(jwsThirdCommit)
		require.Equal(t, 1, second.exit, second.stderr)

		var page struct {
			Items []struct {
				ID         string `json:"id"`
				Number     int    `json:"number"`
				Title      string `json:"title"`
				ProjectKey string `json:"project_key"`
				CommitSHA  string `json:"commit_sha"`
				CaseFile   string `json:"case_file_id"`
				GateResult struct {
					Passed bool `json:"passed"`
				} `json:"gate_result"`
			} `json:"items"`
		}
		require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/pleadings?limit=100")), &page))
		var mine int
		for _, item := range page.Items {
			if item.ProjectKey != "jws-28" {
				continue
			}
			mine++
			assert.Equal(t, 7, item.Number)
			assert.Equal(t, "t", item.Title)
			assert.Equal(t, jwsThirdCommit, item.CommitSHA)
			assert.Equal(t, sc.runFor(t, "jws-28", jwsThirdCommit).ID, item.CaseFile)
			assert.False(t, item.GateResult.Passed, "the verdict of the second run, which failed")
		}
		assert.Equal(t, 1, mine)
	})

	t.Run("judge-with-server-29", func(t *testing.T) {
		sc.declareProjects(t, "jws-29")
		proxy := jwsStartProxy(t, sc.server.url)
		inv := sc.invocation("jws-29", jwsFirstCommit)
		inv.server = proxy.URL
		inv.branch = "feature"
		inv.extra = []string{"--pr-number=3", "--pr-title=filed"}
		filed := sc.judge(t, inv)
		require.Equal(t, 0, filed.exit, filed.stderr)
		require.NotContains(t, filed.said.noteCodes(), "pull_request_not_filed")

		proxy.intercept = func(r *http.Request, body []byte) (int, []byte, bool) {
			if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pleadings") {
				return http.StatusForbidden, []byte(`{"title":"Forbidden","status":403,"detail":"proxy says no"}`), true
			}
			return 0, nil, false
		}
		refused := sc.invocation("jws-29", jwsSecondCommit)
		refused.server = proxy.URL
		refused.branch = "feature"
		refused.extra = []string{"--pr-number=4", "--pr-title=refused"}
		out := sc.judge(t, refused)
		assert.Equal(t, 0, out.exit, out.stderr)
		assert.Equal(t, "pass", out.said.Verdict)
		assert.Contains(t, out.said.noteCodes(), "pull_request_not_filed")

		var page struct {
			Items []struct {
				ProjectKey string `json:"project_key"`
				Number     int    `json:"number"`
			} `json:"items"`
		}
		require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/pleadings?limit=100")), &page))
		var numbers []int
		for _, item := range page.Items {
			if item.ProjectKey == "jws-29" {
				numbers = append(numbers, item.Number)
			}
		}
		assert.Equal(t, []int{3}, numbers)
	})

	t.Run("judge-with-server-30", func(t *testing.T) {
		const space = "jws-space-30"
		patterns := map[string]string{
			"jws-30-a": "//internal/domain/product/...",
			"jws-30-b": "//internal/domain/inventory/...",
			"jws-30-c": "//internal/domain/customer/...",
		}
		declared := func(names ...string) {
			d := jwsDeclaration{space: space}
			for _, name := range names {
				d.projects = append(d.projects, jwsProjectDeclared{name: name, pattern: patterns[name]})
			}
			sc.declare(t, d)
		}
		keysOfSpace := func() []string {
			var detail struct {
				Projects []struct {
					Key string `json:"key"`
				} `json:"projects"`
			}
			require.NoError(t, json.Unmarshal(sc.admin.expect(t, http.StatusOK, get("/gavelspaces/"+space)), &detail))
			keys := []string{}
			for _, project := range detail.Projects {
				keys = append(keys, project.Key)
			}
			return jwsSorted(keys)
		}
		declared("jws-30-a", "jws-30-b")
		for _, name := range []string{"jws-30-a", "jws-30-b"} {
			out := sc.judge(t, sc.invocation(name, jwsFirstCommit))
			require.Equal(t, 0, out.exit, out.stderr)
		}
		require.Equal(t, []string{"jws-30-a", "jws-30-b"}, keysOfSpace())

		declared("jws-30-a", "jws-30-b", "jws-30-c")
		added := sc.judge(t, sc.invocation("jws-30-c", jwsFirstCommit))
		require.Equal(t, 0, added.exit, added.stderr)
		assert.Equal(t, []string{"jws-30-a", "jws-30-b", "jws-30-c"}, keysOfSpace())
	})
	t.Run("judge-31 a run sent with a tool that analysed only part of the project fails and leaves the baseline of the server as it was", func(t *testing.T) {
		s := sc.server
		partialTools := func(extra ...string) []string {
			return append([]string{gprToolFailure("semgrep", "timed out on 3 files", true)}, extra...)
		}
		whole := ppProject(t, s, "jws-31-whole", gprSeverityRule(1000, 1000, 1000))
		seeded, seededRun := gprRecord(t, sc.admin, whole, gprRunRequest{commit: jwsFirstCommit, evidence: []string{gprFindings("note", "f1", "f2"), gprToolsRan()}})
		require.Equal(t, "pass", gprOutcome(seededRun))
		require.Equal(t, []string{"f1", "f2"}, jwsSorted(sc.baselineOf(t, "jws-31-whole")))
		require.Equal(t, false, rnRun(t, sc.admin, seeded)["incomplete"])

		degraded, degradedRun := gprRecord(t, sc.admin, whole, gprRunRequest{commit: jwsSecondCommit, evidence: partialTools(gprFindings("note", "f1", "f3"))})
		fixedButPartial, fixedRun := gprRecord(t, sc.admin, whole, gprRunRequest{commit: jwsThirdCommit, evidence: partialTools(gprFindings("note", "f2"))})

		assert.Equal(t, "fail", gprOutcome(degradedRun))
		assert.Equal(t, "fail", rnRun(t, sc.admin, degraded)["verdict_outcome"])
		for _, ruling := range rnRun(t, sc.admin, degraded)["rulings"].([]any) {
			if ruling.(map[string]any)["subtype"] == "tool_execution" {
				assert.Equal(t, "failed", ruling.(map[string]any)["state"])
				assert.Equal(t, "semgrep: timed out on 3 files", ruling.(map[string]any)["detail"])
			}
		}
		assert.Equal(t, "fail", gprOutcome(fixedRun))
		assert.Equal(t, "fail", rnRun(t, sc.admin, fixedButPartial)["verdict_outcome"])
		assert.Equal(t, []string{"f1", "f2"}, jwsSorted(sc.baselineOf(t, "jws-31-whole")), "neither the new finding enters nor the fixed one leaves")

		recovered, recoveredRun := gprRecord(t, sc.admin, whole, gprRunRequest{commit: "4444444444444444444444444444444444444444", evidence: []string{gprFindings("note", "f1", "f3"), gprToolsRan()}})
		assert.Equal(t, "pass", gprOutcome(recoveredRun), "the same findings from a complete analysis pass")
		assert.Equal(t, "pass", rnRun(t, sc.admin, recovered)["verdict_outcome"])
		assert.Equal(t, []string{"f1", "f3"}, jwsSorted(sc.baselineOf(t, "jws-31-whole")), "and now they do move the baseline")

		first := ppProject(t, s, "jws-31-first", gprSeverityRule(1000, 1000, 1000))
		_, firstRun := gprRecord(t, sc.admin, first, gprRunRequest{commit: jwsFirstCommit, evidence: partialTools(gprFindings("note", "f1"))})
		assert.Equal(t, "fail", gprOutcome(firstRun))
		assert.Empty(t, sc.baselineOf(t, "jws-31-first"), "a first run that did not complete creates no baseline")
		_, completeRun := gprRecord(t, sc.admin, first, gprRunRequest{commit: jwsSecondCommit, evidence: []string{gprFindings("note", "f1"), gprToolsRan()}})
		assert.Equal(t, "pass", gprOutcome(completeRun))
		assert.Equal(t, []string{"f1"}, sc.baselineOf(t, "jws-31-first"), "the complete one creates it")
	})
}

type jwsWorkspaceOutcome struct {
	exit     int
	stdout   string
	stderr   string
	projects map[string]jwsJudgedProject
	order    []string
}

func (sc *jwsScene) judgeWorkspace(t *testing.T, command, commit, server string, asText bool, extra ...string) jwsWorkspaceOutcome {
	t.Helper()
	args := []string{command, "--commit=" + commit, "--branch=main", "--server=" + server, "--token=" + sc.adminToken}
	if !asText {
		args = append(args, "--json")
	}
	args = append(args, extra...)
	stdout, stderr, exit := runGavel(t, sc.workspace, args...)
	out := jwsWorkspaceOutcome{exit: exit, stdout: stdout, stderr: stderr, projects: map[string]jwsJudgedProject{}}
	if !asText && strings.TrimSpace(stdout) != "" {
		var parsed struct {
			Projects []jwsJudgedProject `json:"projects"`
		}
		require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout: %s\nstderr: %s", stdout, stderr)
		for _, project := range parsed.Projects {
			out.projects[project.Name] = project
			out.order = append(out.order, project.Name)
		}
	}
	return out
}

type jwsRefusedScene struct {
	space   string
	refused string
	passing string
	failing string
	order   []string
	baseOf  []string
	runsOf  int
}

func (sc *jwsScene) refusedScene(t *testing.T, prefix string, refusedAt int, foreign bool) *jwsRefusedScene {
	t.Helper()
	scene := &jwsRefusedScene{space: prefix + "-space", refused: prefix + "-x", passing: prefix + "-a", failing: prefix + "-b"}
	if foreign {
		sc.declare(t, jwsDeclaration{space: prefix + "-owner", projects: []jwsProjectDeclared{{name: scene.refused, pattern: "//internal/domain/order/..."}}})
		sc.seed(t, scene.refused)
		scene.baseOf = sc.baselineOf(t, scene.refused)
		require.NotEmpty(t, scene.baseOf, "the project of the other gavelspace has a baseline")
		scene.runsOf = len(sc.runsOf(t, scene.refused))
	}
	others := []string{scene.passing, scene.failing}
	scene.order = append(append(append([]string{}, others[:refusedAt]...), scene.refused), others[refusedAt:]...)
	patterns := map[string]string{scene.refused: "//internal/domain/order/...", scene.passing: "//internal/domain/payment/...", scene.failing: jwsPattern}
	var declared []jwsProjectDeclared
	for _, name := range scene.order {
		project := jwsProjectDeclared{name: name}
		project.pattern = patterns[name]
		if name == scene.failing {
			project.gate = jwsYamlGate(0, 0)
		}
		declared = append(declared, project)
	}
	sc.declare(t, jwsDeclaration{space: scene.space, projects: declared})
	return scene
}

func (sc *jwsScene) reasonOf(t *testing.T, path string, status int) string {
	t.Helper()
	body := sc.admin.expect(t, status, get(path))
	var problem struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
	}
	require.NoError(t, json.Unmarshal(body, &problem))
	if problem.Detail != "" {
		return problem.Detail
	}
	return problem.Title
}

func (scene *jwsRefusedScene) othersKeepTheirVerdict(t *testing.T, sc *jwsScene, out jwsWorkspaceOutcome, commit string) {
	t.Helper()
	require.Len(t, out.projects, 3, "stdout: %s\nstderr: %s", out.stdout, out.stderr)
	assert.Equal(t, scene.order, out.order, "the projects come in the order of gavel.yaml")
	passed := out.projects[scene.passing]
	assert.Equal(t, "pass", passed.Verdict)
	assert.Empty(t, passed.NotJudged)
	assert.Equal(t, "server", passed.JudgedBy)
	failed := out.projects[scene.failing]
	assert.Equal(t, "fail", failed.Verdict)
	assert.Empty(t, failed.NotJudged, "it failed on its own gate and was judged")
	assert.Equal(t, "server", failed.JudgedBy)
	assert.Equal(t, "pass", sc.runFor(t, scene.passing, commit).Verdict)
	assert.Equal(t, "fail", sc.runFor(t, scene.failing, commit).Verdict)
}

func (scene *jwsRefusedScene) refusedStaysAsItWas(t *testing.T, sc *jwsScene) {
	t.Helper()
	assert.Len(t, sc.runsOf(t, scene.refused), scene.runsOf, "no run was sent for the refused project")
	assert.Equal(t, scene.baseOf, sc.baselineOf(t, scene.refused), "its baseline on the server is as it was")
}

func TestServer_JudgeWithServerRefusedProjects(t *testing.T) {
	sc := jwsStartScene(t)

	for position, where := range []string{"first", "in the middle", "last"} {
		t.Run("judge-with-server-05 and judge-with-server-06 the project of another gavelspace is "+where, func(t *testing.T) {
			prefix := fmt.Sprintf("jws-rf%d", position)
			scene := sc.refusedScene(t, prefix, position, true)
			detail := sc.reasonOf(t, "/projects/"+scene.refused+"/baseline?gavelspace="+scene.space, http.StatusConflict)
			require.NotEmpty(t, detail, "the server says why")

			out := sc.judgeWorkspace(t, "judge", jwsSecondCommit, sc.server.url, false)

			assert.Equal(t, 1, out.exit, "stderr: %s", out.stderr)
			scene.othersKeepTheirVerdict(t, sc, out, jwsSecondCommit)
			refused := out.projects[scene.refused]
			assert.Equal(t, "fail", refused.Verdict)
			assert.Contains(t, refused.NotJudged, detail, "the text of the server")
			assert.Empty(t, refused.JudgedBy)
			scene.refusedStaysAsItWas(t, sc)

			asText := sc.judgeWorkspace(t, "judge", jwsThirdCommit, sc.server.url, true)
			assert.Equal(t, 1, asText.exit, "stderr: %s", asText.stderr)
			assert.Contains(t, asText.stdout, scene.refused)
			assert.Contains(t, asText.stdout, detail)
			assert.Contains(t, asText.stdout, "VERDICT: FAIL")
			assert.Equal(t, "pass", sc.runFor(t, scene.passing, jwsThirdCommit).Verdict)
			scene.refusedStaysAsItWas(t, sc)
		})
	}

	t.Run("judge-with-server-05 and judge-with-server-06 control: nobody is refused", func(t *testing.T) {
		scene := sc.refusedScene(t, "jws-rc", 1, false)
		out := sc.judgeWorkspace(t, "judge", jwsSecondCommit, sc.server.url, false)
		assert.Equal(t, 1, out.exit, "one of the three fails on its own gate: %s", out.stderr)
		scene.othersKeepTheirVerdict(t, sc, out, jwsSecondCommit)
		assert.Equal(t, "pass", out.projects[scene.refused].Verdict)
		assert.Empty(t, out.projects[scene.refused].NotJudged)
		assert.Equal(t, "pass", sc.runFor(t, scene.refused, jwsSecondCommit).Verdict)
	})

	t.Run("judge-with-server-05 and judge-with-server-06 every project is refused", func(t *testing.T) {
		scene := sc.refusedScene(t, "jws-ra", 0, false)
		proxy := jwsStartProxy(t, sc.server.url)
		proxy.intercept = func(r *http.Request, _ []byte) (int, []byte, bool) {
			if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/baseline") {
				return http.StatusForbidden, []byte(`{"title":"Forbidden","status":403,"detail":"this token may not read that project"}`), true
			}
			return 0, nil, false
		}
		out := sc.judgeWorkspace(t, "judge", jwsSecondCommit, proxy.URL, false)
		assert.Equal(t, 1, out.exit, "stderr: %s", out.stderr)
		require.Len(t, out.projects, 3, "stdout: %s\nstderr: %s", out.stdout, out.stderr)
		for _, name := range scene.order {
			assert.Equal(t, "fail", out.projects[name].Verdict, name)
			assert.Contains(t, out.projects[name].NotJudged, "this token may not read that project", name)
			sc.assertNothingSent(t, name)
		}
	})

	for _, refusal := range []struct {
		status int
		detail string
	}{{http.StatusForbidden, "this token may not read that project"}, {http.StatusUnprocessableEntity, "that project cannot be judged"}} {
		t.Run(fmt.Sprintf("judge-with-server-05 and judge-with-server-06 a %d in the reading of the baseline of one project", refusal.status), func(t *testing.T) {
			scene := sc.refusedScene(t, fmt.Sprintf("jws-rb%d", refusal.status), 1, false)
			proxy := jwsStartProxy(t, sc.server.url)
			proxy.intercept = func(r *http.Request, _ []byte) (int, []byte, bool) {
				if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/projects/"+scene.refused+"/baseline") {
					return refusal.status, []byte(fmt.Sprintf(`{"title":"Refused","status":%d,"detail":%q}`, refusal.status, refusal.detail)), true
				}
				return 0, nil, false
			}
			out := sc.judgeWorkspace(t, "judge", jwsSecondCommit, proxy.URL, false)
			assert.Equal(t, 1, out.exit, "stderr: %s", out.stderr)
			scene.othersKeepTheirVerdict(t, sc, out, jwsSecondCommit)
			assert.Equal(t, "fail", out.projects[scene.refused].Verdict)
			assert.Contains(t, out.projects[scene.refused].NotJudged, refusal.detail)
			sc.assertNothingSent(t, scene.refused)
		})
	}

	for _, command := range []struct {
		name  string
		verb  string
		extra []string
	}{{"judge without sending", "judge", []string{"--no-baseline-update"}}, {"lint", "lint", nil}} {
		t.Run("judge-with-server-05 and judge-with-server-06 the server refuses the gate of one project in "+command.name, func(t *testing.T) {
			scene := sc.refusedScene(t, "jws-rg"+command.verb+fmt.Sprint(len(command.extra)), 1, false)
			proxy := jwsStartProxy(t, sc.server.url)
			proxy.intercept = func(r *http.Request, _ []byte) (int, []byte, bool) {
				if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/projects/"+scene.refused) {
					return http.StatusConflict, []byte(`{"title":"Conflict","status":409,"detail":"that project belongs to another gavelspace"}`), true
				}
				return 0, nil, false
			}
			out := sc.judgeWorkspace(t, command.verb, jwsSecondCommit, proxy.URL, false, command.extra...)
			assert.Equal(t, 1, out.exit, "stderr: %s", out.stderr)
			require.Len(t, out.projects, 3, "stdout: %s\nstderr: %s", out.stdout, out.stderr)
			assert.Equal(t, "fail", out.projects[scene.refused].Verdict)
			assert.Contains(t, out.projects[scene.refused].NotJudged, "that project belongs to another gavelspace")
			assert.Equal(t, "pass", out.projects[scene.passing].Verdict)
			assert.Empty(t, out.projects[scene.passing].NotJudged)
			assert.Equal(t, "fail", out.projects[scene.failing].Verdict)
			assert.Empty(t, out.projects[scene.failing].NotJudged)
			for _, name := range scene.order {
				sc.assertNothingSent(t, name)
			}
		})
	}

	t.Run("judge-with-server-05 a refusal of one project is a fail in the check that gavel report sends", func(t *testing.T) {
		scene := sc.refusedScene(t, "jws-rr", 1, true)
		out := sc.judgeWorkspace(t, "judge", jwsSecondCommit, sc.server.url, false)
		require.Equal(t, 1, out.exit, "stderr: %s", out.stderr)

		github := jwsStartGitHub(t)
		t.Setenv("GITHUB_API_URL", github.URL)
		t.Setenv("GITHUB_TOKEN", "jws-token")
		t.Setenv("GITHUB_REPOSITORY", "octo/repo")
		stdout, stderr, exit := runGavel(t, sc.workspace, "report", "--project="+scene.refused)
		assert.Equal(t, 0, exit, "stdout: %s\nstderr: %s", stdout, stderr)
		conclusions := github.conclusions()
		require.NotEmpty(t, conclusions, "stdout: %s\nstderr: %s", stdout, stderr)
		assert.Equal(t, []string{"failure"}, conclusions)

		github.forget()
		stdout, stderr, exit = runGavel(t, sc.workspace, "report", "--project="+scene.passing)
		assert.Equal(t, 0, exit, "stdout: %s\nstderr: %s", stdout, stderr)
		assert.Equal(t, []string{"success"}, github.conclusions(), "the control: a project that was judged and passed")
	})

	t.Run("judge-with-server-05 what is about everybody still stops the command once", func(t *testing.T) {
		scene := sc.refusedScene(t, "jws-rs", 1, false)
		stopped := func(t *testing.T, server string) {
			t.Helper()
			for _, asText := range []bool{false, true} {
				out := sc.judgeWorkspace(t, "judge", jwsSecondCommit, server, asText)
				assert.Equal(t, 1, out.exit, "text=%v stderr: %s", asText, out.stderr)
				assert.Empty(t, out.projects)
				assert.NotContains(t, out.stdout, `"verdict"`)
				assert.NotContains(t, out.stdout, "VERDICT")
				assert.Equal(t, 1, strings.Count(out.stderr, "could not be read"), "said once: %s", out.stderr)
			}
			for _, name := range scene.order {
				sc.assertNothingSent(t, name)
			}
		}
		t.Run("the server does not answer", func(t *testing.T) { stopped(t, jwsClosedURL(t)) })
		t.Run("the server fails", func(t *testing.T) {
			proxy := jwsStartProxy(t, sc.server.url)
			proxy.intercept = func(r *http.Request, _ []byte) (int, []byte, bool) {
				if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/projects/"+scene.refused+"/baseline") {
					return http.StatusInternalServerError, []byte(`{"title":"Internal Server Error","status":500}`), true
				}
				return 0, nil, false
			}
			stopped(t, proxy.URL)
		})
	})
}

type jwsGitHub struct {
	URL   string
	mu    sync.Mutex
	taken []string
}

func jwsStartGitHub(t *testing.T) *jwsGitHub {
	t.Helper()
	fake := &jwsGitHub{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/check-runs") {
			var run struct {
				Conclusion string `json:"conclusion"`
			}
			_ = json.Unmarshal(body, &run)
			fake.mu.Lock()
			fake.taken = append(fake.taken, run.Conclusion)
			fake.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":1,"html_url":"https://example.test/check/1"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	fake.URL = srv.URL
	return fake
}

func (g *jwsGitHub) conclusions() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.taken...)
}

func (g *jwsGitHub) forget() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.taken = nil
}

func (sc *jwsScene) assertNothingSent(t *testing.T, project string) {
	t.Helper()
	status, body := sc.admin.send(t, get("/projects/"+project+"/casefiles?limit=200"))
	if status == http.StatusNotFound {
		return
	}
	require.Equal(t, http.StatusOK, status, string(body))
	var page struct {
		Items []jwsStoredRun `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &page))
	assert.Empty(t, page.Items, "no run of %s is on the server", project)
}
