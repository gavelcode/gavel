//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	corpusTemporaryPassword = "corpus-temporary-pass-1!"
	corpusOwnPassword       = "corpus-own-pass-12!"
	corpusUnknownID         = "00000000-0000-4000-8000-000000000000"
)

type corpusScene struct {
	api    string
	url    string
	dsn    string
	boss   corpusCaller
	people atomic.Int64
}

type corpusCaller struct {
	api    string
	cookie *http.Cookie
	bearer string
}

type corpusFinding struct {
	Tool        string `json:"tool"`
	RuleID      string `json:"rule_id"`
	Severity    string `json:"severity"`
	FilePath    string `json:"file_path"`
	Line        int    `json:"line"`
	Message     string `json:"message"`
	Fingerprint string `json:"fingerprint"`
}

type corpusRun struct {
	commit       string
	branch       string
	startedAt    string
	absolute     bool
	open         bool
	findings     []corpusFinding
	moreFindings [][]corpusFinding
	source       map[string]string
}

type corpusListedFinding struct {
	Tool        string `json:"tool"`
	RuleID      string `json:"rule_id"`
	Severity    string `json:"severity"`
	FilePath    string `json:"file_path"`
	Line        int    `json:"line"`
	Fingerprint string `json:"fingerprint"`
	Status      string `json:"status"`
	Branch      string `json:"branch"`
	CommitSHA   string `json:"commit_sha"`
	ProjectKey  string `json:"project_key"`
	RunID       string `json:"casefile_id"`
}

type corpusDay struct {
	Day            string   `json:"day"`
	Total          *int     `json:"total_findings"`
	FormerBranches []string `json:"former_branches"`
}

func newCorpusFinding(fingerprint string) corpusFinding {
	return corpusFinding{
		Tool:        "golangci-lint",
		RuleID:      "errcheck",
		Severity:    "error",
		FilePath:    "app/a.go",
		Line:        10,
		Message:     "message of " + fingerprint,
		Fingerprint: fingerprint,
	}
}

func (f corpusFinding) severity(severity string) corpusFinding {
	f.Severity = severity
	return f
}

func (f corpusFinding) at(path string, line int) corpusFinding {
	f.FilePath = path
	f.Line = line
	return f
}

func (f corpusFinding) byTool(tool string) corpusFinding {
	f.Tool = tool
	return f
}

func (f corpusFinding) forRule(rule string) corpusFinding {
	f.RuleID = rule
	return f
}

func corpusFindings(prefix string, count int) []corpusFinding {
	made := make([]corpusFinding, 0, count)
	for i := 0; i < count; i++ {
		fingerprint := fmt.Sprintf("%s-%03d", prefix, i)
		made = append(made, newCorpusFinding(fingerprint).at(fmt.Sprintf("src/%s/file_%03d.go", prefix, i), 1+i))
	}
	return made
}

func corpusFingerprintsOf(items []corpusListedFinding) []string {
	found := make([]string, 0, len(items))
	for _, item := range items {
		found = append(found, item.Fingerprint)
	}
	sort.Strings(found)
	return found
}

func corpusMoment(ago time.Duration) string {
	return time.Now().Add(-ago).UTC().Format(time.RFC3339Nano)
}

func startCorpusScene(t *testing.T, purpose string) *corpusScene {
	t.Helper()
	dsn, _ := ownDatabase(t, purpose)
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	logs := &lockedBuffer{}

	cmd := exec.Command(serverBinary(t), "serve")
	cmd.Env = []string{
		"GAVEL_DATABASE_URL=" + dsn,
		"GAVEL_ADDR=" + addr,
		"GAVEL_SECURE_COOKIES=false",
		"GAVEL_ADMIN_PASSWORD=" + adminPassword,
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + os.Getenv("PATH"),
	}
	cmd.Stdout = logs
	cmd.Stderr = logs
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	url := "http://" + addr
	require.Eventually(t, func() bool {
		resp, err := http.Get(url + "/api/v1/health")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 30*time.Second, 50*time.Millisecond, "the server answers /health: %s", logs.String())

	scene := &corpusScene{api: url + "/api/v1", url: url, dsn: dsn}
	scene.boss = corpusCaller{api: scene.api, cookie: adminSession(t, url)}
	return scene
}

func (c corpusCaller) send(t *testing.T, method, path, body string) (int, []byte) {
	t.Helper()
	return sendJSON(t, method, c.api+path, body, c.cookie, c.bearer)
}

func (c corpusCaller) expect(t *testing.T, want int, method, path, body string) []byte {
	t.Helper()
	status, answer := c.send(t, method, path, body)
	require.Equal(t, want, status, "%s %s: %s", method, path, answer)
	return answer
}

func (c corpusCaller) status(t *testing.T, path string) int {
	t.Helper()
	status, _ := c.send(t, http.MethodGet, path, "")
	return status
}

func (c corpusCaller) read(t *testing.T, path string, into any) {
	t.Helper()
	body := c.expect(t, http.StatusOK, http.MethodGet, path, "")
	require.NoError(t, json.Unmarshal(body, into), "GET %s: %s", path, body)
}

func (c corpusCaller) listFindings(t *testing.T, query string) []corpusListedFinding {
	t.Helper()
	var page struct {
		Items []corpusListedFinding `json:"items"`
	}
	c.read(t, "/findings?"+query, &page)
	return page.Items
}

func (c corpusCaller) everyFinding(t *testing.T, query string) []corpusListedFinding {
	t.Helper()
	var all []corpusListedFinding
	cursor := ""
	for {
		path := "/findings?limit=200&" + query
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		var page struct {
			Items      []corpusListedFinding `json:"items"`
			NextCursor *string               `json:"next_cursor"`
		}
		c.read(t, path, &page)
		all = append(all, page.Items...)
		if page.NextCursor == nil {
			return all
		}
		cursor = *page.NextCursor
	}
}

func (c corpusCaller) history(t *testing.T, query string) []corpusDay {
	t.Helper()
	var answer struct {
		Items []corpusDay `json:"items"`
	}
	c.read(t, "/findings/history?"+query, &answer)
	return answer.Items
}

func (c corpusCaller) createProject(t *testing.T, key string, withGate bool) projectOnServer {
	t.Helper()
	created := projectOnServer{Key: key}
	body := c.expect(t, http.StatusCreated, http.MethodPost, "/projects",
		fmt.Sprintf(`{"key":%q,"name":%q,"target_pattern":"//..."}`, key, key))
	require.NoError(t, json.Unmarshal(body, &created))
	if withGate {
		c.expect(t, http.StatusNoContent, http.MethodPut, "/projects/"+key+"/quality-gate",
			`{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":0,"max_warning":100000,"max_note":100000}}}]}`)
	}
	return created
}

func (c corpusCaller) gavelspace(t *testing.T, name string, projects ...projectOnServer) {
	t.Helper()
	c.expect(t, http.StatusCreated, http.MethodPost, "/gavelspaces", fmt.Sprintf(`{"name":%q}`, name))
	for _, project := range projects {
		c.expect(t, http.StatusNoContent, http.MethodPost, "/gavelspaces/"+name+"/projects", fmt.Sprintf(`{"project_id":%q}`, project.ID))
	}
}

func (c corpusCaller) record(t *testing.T, projectID string, run corpusRun) string {
	t.Helper()
	branch := run.branch
	if branch == "" {
		branch = "main"
	}
	request := map[string]any{"project_id": projectID, "commit_sha": run.commit, "branch": branch}
	if run.startedAt != "" {
		request["started_at"] = run.startedAt
	}
	if run.absolute {
		request["fresh_evaluation"] = true
	}
	encoded, err := json.Marshal(request)
	require.NoError(t, err)
	var opened struct {
		ID string `json:"case_file_id"`
	}
	require.NoError(t, json.Unmarshal(c.expect(t, http.StatusCreated, http.MethodPost, "/casefiles", string(encoded)), &opened))

	batches := append([][]corpusFinding{run.findings}, run.moreFindings...)
	for _, batch := range batches {
		if batch == nil {
			continue
		}
		evidence, err := json.Marshal(map[string]any{
			"subtype": "code_quality", "source": "corpus", "collected_at": time.Now().UTC().Format(time.RFC3339), "findings": batch,
		})
		require.NoError(t, err)
		c.expect(t, http.StatusCreated, http.MethodPost, "/casefiles/"+opened.ID+"/evidence", string(evidence))
	}
	if len(run.source) > 0 {
		files := make([]map[string]string, 0, len(run.source))
		for path, content := range run.source {
			files = append(files, map[string]string{"path": path, "content": content})
		}
		encodedFiles, err := json.Marshal(map[string]any{"files": files})
		require.NoError(t, err)
		c.expect(t, http.StatusNoContent, http.MethodPost, "/casefiles/"+opened.ID+"/source", string(encodedFiles))
	}
	if !run.open {
		c.finalize(t, opened.ID)
	}
	return opened.ID
}

func (c corpusCaller) finalize(t *testing.T, runID string) string {
	t.Helper()
	var answered struct {
		Verdict struct {
			Outcome string `json:"outcome"`
		} `json:"verdict"`
	}
	body := c.expect(t, http.StatusOK, http.MethodPost, "/casefiles/"+runID+"/finalize", `{"tests":"passed"}`)
	require.NoError(t, json.Unmarshal(body, &answered), string(body))
	return answered.Verdict.Outcome
}

func (c corpusCaller) outcomeOf(t *testing.T, runID string) string {
	t.Helper()
	var run struct {
		Outcome  string `json:"verdict_outcome"`
		Absolute bool   `json:"absolute"`
		Total    int    `json:"total_findings"`
	}
	c.read(t, "/casefiles/"+runID, &run)
	return run.Outcome
}

func (c corpusCaller) sourceOf(t *testing.T, runID, path string) string {
	t.Helper()
	var source struct {
		Content string `json:"content"`
	}
	c.read(t, "/casefiles/"+runID+"/source?path="+path, &source)
	return source.Content
}

func (s *corpusScene) mint(t *testing.T, c corpusCaller, scopes ...string) corpusCaller {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"name": "corpus", "scopes": scopes})
	require.NoError(t, err)
	var minted struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(c.expect(t, http.StatusCreated, http.MethodPost, "/me/tokens", string(encoded)), &minted))
	return corpusCaller{api: s.api, bearer: minted.Token}
}

func (s *corpusScene) person(t *testing.T, role string) corpusCaller {
	t.Helper()
	n := s.people.Add(1)
	email := fmt.Sprintf("%s-%d@corpus.example", role, n)
	s.boss.expect(t, http.StatusCreated, http.MethodPost, "/admin/users",
		fmt.Sprintf(`{"email":%q,"display_name":"Corpus %d","password":%q,"role":%q}`, email, n, corpusTemporaryPassword, role))
	return corpusCaller{api: s.api, cookie: settledSession(t, s.url, email, corpusTemporaryPassword)}
}

func (s *corpusScene) otherOrganization(t *testing.T, slug string) corpusCaller {
	t.Helper()
	email := "owner@" + slug + ".example"
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	provision := exec.CommandContext(ctx, serverBinary(t), "tenant", "provision",
		"--slug", slug, "--display-name", slug, "--admin-email", email, "--admin-password", corpusTemporaryPassword)
	provision.Env = []string{
		"GAVEL_DATABASE_URL=" + s.dsn,
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + os.Getenv("PATH"),
	}
	output, err := provision.CombinedOutput()
	require.NoError(t, err, "provision %s: %s", slug, output)

	first := s.signIn(t, email, corpusTemporaryPassword, slug)
	status, body := sendJSON(t, http.MethodPost, s.api+"/me/password",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, corpusTemporaryPassword, corpusOwnPassword), first, "")
	require.Equal(t, http.StatusNoContent, status, string(body))
	return corpusCaller{api: s.api, cookie: s.signIn(t, email, corpusOwnPassword, slug)}
}

func (s *corpusScene) signIn(t *testing.T, email, password, tenant string) *http.Cookie {
	t.Helper()
	body := fmt.Sprintf(`{"email":%q,"password":%q,"tenant":%q}`, email, password, tenant)
	resp, err := http.Post(s.api+"/sessions", "application/json", bytes.NewBufferString(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode, "sign in %s of %s", email, tenant)
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "gavel_session" {
			return cookie
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func TestServer_FindingsPromises(t *testing.T) {
	scene := startCorpusScene(t, "findings_promises")
	boss := scene.boss

	t.Run("findings-01", func(t *testing.T) {
		project := boss.createProject(t, "f01", true)
		a, b := newCorpusFinding("f01-a"), newCorpusFinding("f01-b")
		boss.record(t, project.ID, corpusRun{commit: "f01-main", findings: []corpusFinding{a}})
		pullRequestRun := boss.record(t, project.ID, corpusRun{commit: "f01-pr", branch: "feature/f01", findings: []corpusFinding{a, b}})

		require.Equal(t, []string{"f01-a", "f01-b"}, corpusFingerprintsOf(boss.listFindings(t, "casefile_id="+pullRequestRun)))
		assert.Equal(t, []string{"f01-a"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID)))
	})

	t.Run("findings-02", func(t *testing.T) {
		project := boss.createProject(t, "f02", true)
		a, b := newCorpusFinding("f02-a"), newCorpusFinding("f02-b")
		boss.record(t, project.ID, corpusRun{commit: "f02-1", findings: []corpusFinding{a}})
		before := corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID))
		require.Equal(t, []string{"f02-a"}, before)

		open := boss.record(t, project.ID, corpusRun{commit: "f02-2", findings: []corpusFinding{a, b}, open: true})

		require.Equal(t, []string{"f02-a", "f02-b"}, corpusFingerprintsOf(boss.listFindings(t, "casefile_id="+open)))
		assert.Equal(t, before, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID)))

		boss.finalize(t, open)
		assert.Equal(t, []string{"f02-a", "f02-b"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID)))
	})

	t.Run("findings-06", func(t *testing.T) {
		project := boss.createProject(t, "f06", true)
		boss.record(t, project.ID, corpusRun{commit: "f06-1", findings: []corpusFinding{newCorpusFinding("f06-a")}})
		for _, accepted := range []string{"severity=error", "status=new"} {
			require.Equal(t, []string{"f06-a"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&"+accepted)), accepted)
		}

		severity, severityBody := boss.send(t, http.MethodGet, "/findings?severity=critical", "")
		assert.Equal(t, http.StatusBadRequest, severity)
		for _, accepted := range []string{"error", "warning", "note"} {
			assert.Contains(t, string(severityBody), accepted)
		}
		status, statusBody := boss.send(t, http.MethodGet, "/findings?status=old", "")
		assert.Equal(t, http.StatusBadRequest, status)
		for _, accepted := range []string{"new", "existing", "not_compared"} {
			assert.Contains(t, string(statusBody), accepted)
		}
	})

	t.Run("findings-07", func(t *testing.T) {
		project := boss.createProject(t, "f07", true)
		boss.record(t, project.ID, corpusRun{commit: "f07-1", findings: []corpusFinding{newCorpusFinding("f07-a")}})
		boss.gavelspace(t, "f07-space", project)
		require.Equal(t, []string{"f07-a"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID)))
		require.Equal(t, []string{"f07-a"}, corpusFingerprintsOf(boss.listFindings(t, "gavelspace=f07-space")))

		assert.Equal(t, http.StatusNotFound, boss.status(t, "/findings?project_id="+corpusUnknownID))
		assert.Equal(t, http.StatusNotFound, boss.status(t, "/findings?gavelspace=f07-no-such-space"))
		assert.Equal(t, http.StatusNotFound, boss.status(t, "/findings?casefile_id="+corpusUnknownID))
	})

	t.Run("findings-08", func(t *testing.T) {
		other := scene.otherOrganization(t, "orgb08")
		mine := boss.createProject(t, "f08-shared-key", true)
		theirs := other.createProject(t, "f08-shared-key", true)
		boss.record(t, mine.ID, corpusRun{commit: "f08-mine", findings: []corpusFinding{newCorpusFinding("f08-mine")}})
		theirRun := other.record(t, theirs.ID, corpusRun{commit: "f08-theirs", findings: []corpusFinding{newCorpusFinding("f08-theirs")}})

		mineSeen := corpusFingerprintsOf(boss.everyFinding(t, ""))
		theirsSeen := corpusFingerprintsOf(other.everyFinding(t, ""))
		require.Contains(t, mineSeen, "f08-mine")
		require.Equal(t, []string{"f08-theirs"}, theirsSeen)
		assert.NotContains(t, mineSeen, "f08-theirs")
		assert.Empty(t, boss.listFindings(t, "fingerprint=f08-theirs"))
		assert.Equal(t, []string{"f08-theirs"}, corpusFingerprintsOf(other.listFindings(t, "fingerprint=f08-theirs")))
		assert.Equal(t, http.StatusNotFound, boss.status(t, "/findings?casefile_id="+theirRun))
		assert.Equal(t, http.StatusNotFound, boss.status(t, "/findings?project_id="+theirs.ID))
		assert.Empty(t, other.listFindings(t, "fingerprint=f08-mine"))
	})

	t.Run("findings-09", func(t *testing.T) {
		project := boss.createProject(t, "f09", true)
		boss.record(t, project.ID, corpusRun{commit: "f09-1", findings: []corpusFinding{newCorpusFinding("f09-a")}})
		boss.gavelspace(t, "f09-space", project)
		reading := scene.mint(t, boss, "read")
		require.Equal(t, http.StatusOK, reading.status(t, "/findings"))
		require.Equal(t, http.StatusOK, reading.status(t, "/findings/history?gavelspace=f09-space"))

		ingesting := scene.mint(t, boss, "ingest")
		assert.Equal(t, http.StatusForbidden, ingesting.status(t, "/findings"))
		assert.Equal(t, http.StatusForbidden, ingesting.status(t, "/findings/history?gavelspace=f09-space"))
	})

	t.Run("findings-10", func(t *testing.T) {
		other := scene.otherOrganization(t, "orgb10")
		theirs := other.createProject(t, "f10-theirs", true)
		theirRun := other.record(t, theirs.ID, corpusRun{
			commit:   "f10-theirs",
			findings: []corpusFinding{newCorpusFinding("f10-a")},
			source:   map[string]string{"secret/x.go": "package secret\n"},
		})
		require.Equal(t, "package secret\n", other.sourceOf(t, theirRun, "secret/x.go"))

		status, body := boss.send(t, http.MethodGet, "/casefiles/"+theirRun+"/source?path=secret/x.go", "")
		assert.Equal(t, http.StatusNotFound, status)
		assert.NotContains(t, string(body), "package secret")
	})

	t.Run("findings-11", func(t *testing.T) {
		project := boss.createProject(t, "f11", true)
		first := "package s\n\nvar first = 1\n"
		second := "package s\n\n// new\n// lines\nvar second = 2\n"
		firstRun := boss.record(t, project.ID, corpusRun{commit: "f11-1", findings: []corpusFinding{newCorpusFinding("f11-a").at("app/s.go", 3)}, source: map[string]string{"app/s.go": first}})
		secondRun := boss.record(t, project.ID, corpusRun{commit: "f11-2", findings: []corpusFinding{newCorpusFinding("f11-a").at("app/s.go", 5)}, source: map[string]string{"app/s.go": second}})

		firstFinding := boss.listFindings(t, "casefile_id="+firstRun)
		require.Len(t, firstFinding, 1)
		require.Equal(t, 3, firstFinding[0].Line)
		assert.Equal(t, first, boss.sourceOf(t, firstFinding[0].RunID, "app/s.go"))
		assert.Equal(t, second, boss.sourceOf(t, secondRun, "app/s.go"))
	})

	t.Run("findings-13", func(t *testing.T) {
		project := boss.createProject(t, "f13", true)
		finding := newCorpusFinding("f13-a")
		firstRun := boss.record(t, project.ID, corpusRun{commit: "f13-1", findings: []corpusFinding{finding}})
		secondRun := boss.record(t, project.ID, corpusRun{commit: "f13-2", findings: []corpusFinding{finding, newCorpusFinding("f13-b")}})

		statuses := map[string]string{}
		for _, listed := range boss.listFindings(t, "casefile_id="+secondRun) {
			statuses[listed.Fingerprint] = listed.Status
		}
		assert.Equal(t, map[string]string{"f13-a": "existing", "f13-b": "new"}, statuses)
		assert.Equal(t, "new", boss.listFindings(t, "casefile_id="+firstRun)[0].Status)
	})

	t.Run("findings-14", func(t *testing.T) {
		project := boss.createProject(t, "f14", true)
		boss.gavelspace(t, "f14-space", project)
		boss.record(t, project.ID, corpusRun{commit: "f14-1", findings: corpusFindings("f14", 3)})

		days := boss.history(t, "gavelspace=f14-space&days=7")

		require.Len(t, days, 7)
		for i, day := range days[:6] {
			assert.Nil(t, day.Total, "day %d (%s) was measured by nobody", i, day.Day)
		}
		require.NotNil(t, days[6].Total)
		assert.Equal(t, 3, *days[6].Total)
	})

	t.Run("findings-15", func(t *testing.T) {
		project := boss.createProject(t, "f15", true)
		sibling := boss.createProject(t, "f15-sibling", true)
		boss.record(t, project.ID, corpusRun{commit: "f15-1", findings: []corpusFinding{
			newCorpusFinding("f15-1").byTool("semgrep").at("pkg/zzf15/a.go", 1),
			newCorpusFinding("f15-2").byTool("semgrep").at("pkg/b.go", 2),
			newCorpusFinding("f15-3").byTool("semgrep").severity("warning").at("pkg/zzf15/c.go", 3),
			newCorpusFinding("f15-4").byTool("golangci-lint").at("pkg/zzf15/d.go", 4),
		}})
		boss.record(t, sibling.ID, corpusRun{commit: "f15s-1", findings: []corpusFinding{
			newCorpusFinding("f15s-1").byTool("semgrep").at("pkg/zzf15/a.go", 1),
		}})

		everything := "tool=semgrep&severity=error&status=new&file_path=zzf15"
		require.Equal(t, []string{"f15-1", "f15s-1"}, corpusFingerprintsOf(boss.listFindings(t, everything)))
		require.Equal(t, []string{"f15-1", "f15-2", "f15-3"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&tool=semgrep")))
		require.Equal(t, []string{"f15-1", "f15-2", "f15-4"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&severity=error")))
		require.Equal(t, []string{"f15-1", "f15-3", "f15-4"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&file_path=zzf15")))

		assert.Equal(t, []string{"f15-1"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&"+everything)))
		assert.Empty(t, boss.listFindings(t, "project_id="+project.ID+"&tool=semgrep&severity=error&status=existing&file_path=zzf15"))
	})

	t.Run("findings-16", func(t *testing.T) {
		project := boss.createProject(t, "f16", true)
		boss.record(t, project.ID, corpusRun{commit: "f16-1", findings: []corpusFinding{
			newCorpusFinding("f16-a").at("services/payments/handler.go", 1),
			newCorpusFinding("f16-b").at("services/other.go", 1),
		}})

		for _, typed := range []string{"HANDLER", "handler", "Ndl", "payments/h"} {
			assert.Equal(t, []string{"f16-a"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&file_path="+typed)), typed)
		}
	})

	t.Run("findings-17", func(t *testing.T) {
		project := boss.createProject(t, "f17", true)
		boss.record(t, project.ID, corpusRun{commit: "f17-1", findings: []corpusFinding{
			newCorpusFinding("f17-underscore").at("p/a_b.go", 1),
			newCorpusFinding("f17-letter").at("p/axb.go", 1),
			newCorpusFinding("f17-percent").at("p/100%.go", 1),
		}})
		require.Len(t, boss.listFindings(t, "project_id="+project.ID), 3)

		assert.Equal(t, []string{"f17-underscore"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&file_path=a_b")))
		assert.Equal(t, []string{"f17-underscore"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&file_path=_")))
		assert.Equal(t, []string{"f17-percent"}, corpusFingerprintsOf(boss.listFindings(t, "project_id="+project.ID+"&file_path=%25")))
	})

	t.Run("findings-18", func(t *testing.T) {
		project := boss.createProject(t, "f18", true)
		same := newCorpusFinding("f18-dup")
		warningFirst := boss.record(t, project.ID, corpusRun{
			commit:       "f18-1",
			findings:     []corpusFinding{same.severity("warning")},
			moreFindings: [][]corpusFinding{{same.severity("error")}},
		})
		errorFirst := boss.record(t, project.ID, corpusRun{
			commit:       "f18-2",
			findings:     []corpusFinding{same.severity("error"), same.severity("warning"), same.severity("note")},
			moreFindings: [][]corpusFinding{{same.severity("warning")}},
		})

		for _, run := range []string{warningFirst, errorFirst} {
			listed := boss.listFindings(t, "casefile_id="+run)
			require.Len(t, listed, 1)
			assert.Equal(t, "error", listed[0].Severity)
		}
	})

	t.Run("findings-20", func(t *testing.T) {
		project := boss.createProject(t, "f20", true)
		sent := corpusFindings("f20", 500)
		boss.record(t, project.ID, corpusRun{commit: "f20-1", findings: sent})

		seen := map[string]int{}
		pages := 0
		cursor := ""
		for {
			path := "/findings?limit=50&project_id=" + project.ID
			if cursor != "" {
				path += "&cursor=" + cursor
			}
			var page struct {
				Items      []corpusListedFinding `json:"items"`
				NextCursor *string               `json:"next_cursor"`
			}
			boss.read(t, path, &page)
			pages++
			for _, item := range page.Items {
				seen[item.Fingerprint]++
			}
			if page.NextCursor == nil {
				break
			}
			cursor = *page.NextCursor
		}

		assert.Equal(t, 10, pages)
		require.Len(t, seen, 500)
		for _, finding := range sent {
			assert.Equal(t, 1, seen[finding.Fingerprint], finding.Fingerprint)
		}
	})

	t.Run("findings-22", func(t *testing.T) {
		project := boss.createProject(t, "f22", true)
		boss.record(t, project.ID, corpusRun{commit: "f22-1", findings: []corpusFinding{newCorpusFinding("f22-a")}})
		boss.expect(t, http.StatusNoContent, http.MethodPut, "/projects/f22/default-branch", `{"default_branch":"develop"}`)

		listed := boss.listFindings(t, "project_id="+project.ID)
		require.Len(t, listed, 1)
		assert.Equal(t, "main", listed[0].Branch)

		boss.record(t, project.ID, corpusRun{commit: "f22-2", branch: "develop", findings: []corpusFinding{newCorpusFinding("f22-b")}})
		after := boss.listFindings(t, "project_id="+project.ID)
		require.Len(t, after, 1)
		assert.Equal(t, "develop", after[0].Branch)
	})

	t.Run("findings-26", func(t *testing.T) {
		project := boss.createProject(t, "f26", true)
		boss.gavelspace(t, "f26-space", project)
		hundred := corpusFindings("f26", 100)
		for i := 1; i <= 3; i++ {
			boss.record(t, project.ID, corpusRun{commit: fmt.Sprintf("f26-%d", i), findings: hundred})
		}

		days := boss.history(t, "gavelspace=f26-space&days=2")

		require.Len(t, days, 2)
		assert.Nil(t, days[0].Total)
		require.NotNil(t, days[1].Total)
		assert.Equal(t, 100, *days[1].Total)
	})

	t.Run("findings-27", func(t *testing.T) {
		project := boss.createProject(t, "f27", true)
		boss.gavelspace(t, "f27-space", project)
		boss.record(t, project.ID, corpusRun{commit: "f27-1", startedAt: corpusMoment(2 * 24 * time.Hour), findings: corpusFindings("f27", 40)})

		days := boss.history(t, "gavelspace=f27-space&days=4")

		require.Len(t, days, 4)
		assert.Nil(t, days[0].Total)
		for i, day := range days[1:] {
			require.NotNil(t, day.Total, "day %s", day.Day)
			assert.Equal(t, 40, *day.Total, "day %d (%s)", i+1, day.Day)
		}
	})

	t.Run("findings-28", func(t *testing.T) {
		project := boss.createProject(t, "f28", true)
		boss.gavelspace(t, "f28-space", project)
		boss.record(t, project.ID, corpusRun{commit: "f28-1", findings: corpusFindings("f28", 2)})
		require.Equal(t, http.StatusOK, boss.status(t, "/findings/history?gavelspace=f28-space&days=1"))

		for _, days := range []string{"0", "91"} {
			assert.Equal(t, http.StatusBadRequest, boss.status(t, "/findings/history?gavelspace=f28-space&days="+days), "days=%s", days)
		}
		longest := boss.history(t, "gavelspace=f28-space&days=90")
		require.Len(t, longest, 90)
		previous, err := time.Parse("2006-01-02", longest[0].Day)
		require.NoError(t, err)
		for _, day := range longest[1:] {
			current, err := time.Parse("2006-01-02", day.Day)
			require.NoError(t, err)
			assert.Equal(t, previous.AddDate(0, 0, 1), current, "the days go one after the other, the oldest first")
			previous = current
		}
	})

	t.Run("findings-29", func(t *testing.T) {
		project := boss.createProject(t, "f29", true)
		boss.gavelspace(t, "f29-space", project)
		boss.record(t, project.ID, corpusRun{commit: "f29-1", findings: corpusFindings("f29", 2)})
		boss.expect(t, http.StatusNoContent, http.MethodPut, "/projects/f29/default-branch", `{"default_branch":"develop"}`)

		before := boss.history(t, "gavelspace=f29-space&days=2")
		require.Len(t, before, 2)
		require.NotNil(t, before[1].Total)
		assert.Equal(t, 2, *before[1].Total)
		assert.Equal(t, []string{"main"}, before[1].FormerBranches)

		boss.record(t, project.ID, corpusRun{commit: "f29-2", branch: "develop", findings: corpusFindings("f29d", 3)})
		after := boss.history(t, "gavelspace=f29-space&days=2")
		require.NotNil(t, after[1].Total)
		assert.Equal(t, 3, *after[1].Total)
		assert.Empty(t, after[1].FormerBranches)
	})
}
