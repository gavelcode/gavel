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
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	orgBootstrapPassword = "org-bootstrap-pass-1!"
	orgSettledPassword   = "org-settled-pass-1!"
	orgTemporaryPassword = "org-temporary-pass-1!"
)

type orgServer struct {
	tokensServer
}

type orgScene struct {
	slug         string
	adminEmail   string
	admin        caller
	adminToken   string
	adminTokenID string
	readToken    string
	project      projectOnServer
	runID        string
	openRunID    string
	pleadingID   string
	space        string
	member       person
	memberToken  mintedToken
	tenantID     string
}

func (s *orgServer) operator(t *testing.T, args ...string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, serverBinary(t), args...)
	cmd.Env = []string{"GAVEL_DATABASE_URL=" + s.dsn, "HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH")}
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if err == nil {
		return output.String(), 0
	}
	exitErr, ok := err.(*exec.ExitError)
	require.True(t, ok, "run %v: %v", args, err)
	return output.String(), exitErr.ExitCode()
}

func (s *orgServer) provision(t *testing.T, slug string, extra ...string) (string, int) {
	t.Helper()
	args := append([]string{"tenant", "provision", "--slug", slug, "--display-name", slug, "--admin-email", "admin@" + slug + ".test"}, extra...)
	return s.operator(t, args...)
}

func (s *orgServer) signIn(t *testing.T, tenant, email, password string) (int, *http.Cookie, []byte) {
	t.Helper()
	body := fmt.Sprintf(`{"tenant":%q,"email":%q,"password":%q}`, tenant, email, password)
	resp, err := http.Post(s.api+"/sessions", "application/json", bytes.NewBufferString(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	var buf bytes.Buffer
	_, err = buf.ReadFrom(resp.Body)
	require.NoError(t, err)
	for _, c := range resp.Cookies() {
		if c.Name == "gavel_session" && c.Value != "" {
			return resp.StatusCode, c, buf.Bytes()
		}
	}
	return resp.StatusCode, nil, buf.Bytes()
}

func (s *orgServer) settle(t *testing.T, tenant, email, temporary string) *http.Cookie {
	t.Helper()
	status, cookie, body := s.signIn(t, tenant, email, temporary)
	require.Equal(t, http.StatusOK, status, string(body))
	changed, answer := sendJSON(t, http.MethodPost, s.api+"/me/password",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, temporary, orgSettledPassword), cookie, "")
	require.Equal(t, http.StatusNoContent, changed, string(answer))
	status, cookie, body = s.signIn(t, tenant, email, orgSettledPassword)
	require.Equal(t, http.StatusOK, status, string(body))
	return cookie
}

func (s *orgServer) addPerson(t *testing.T, as caller, tenant, email, role, password string) person {
	t.Helper()
	body := as.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/admin/users",
		fmt.Sprintf(`{"email":%q,"display_name":%q,"password":%q,"role":%q}`, email, email, password, role)})
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &created))
	return person{ID: created.ID, Email: email}
}

func (s *orgServer) sceneOf(t *testing.T, slug string, admin caller, adminEmail string) *orgScene {
	t.Helper()
	scene := &orgScene{slug: slug, adminEmail: adminEmail, admin: admin}
	everything := s.mint(t, admin, []string{"read", "ingest", "project_sync", "admin"}, 0)
	scene.adminToken = everything.Token
	scene.adminTokenID = everything.ID
	scene.readToken = s.mint(t, admin, []string{"read"}, 0).Token
	var me struct {
		TenantID string `json:"tenant_id"`
	}
	require.NoError(t, json.Unmarshal(admin.expect(t, http.StatusOK, get("/me")), &me))
	scene.tenantID = me.TenantID
	scene.project = createProject(t, s.url, admin.cookie, slug+"-proj")
	return scene
}

func (s *orgServer) addMember(t *testing.T, scene *orgScene) {
	t.Helper()
	scene.member = s.addPerson(t, scene.admin, scene.slug, "member@"+scene.slug+".test", "maintainer", orgTemporaryPassword)
	scene.member.Session = s.settle(t, scene.slug, scene.member.Email, orgTemporaryPassword)
	scene.memberToken = s.mint(t, s.asSession(scene.member.Session), []string{"read"}, 0)
}

func (s *orgServer) newOrganization(t *testing.T, slug string) *orgScene {
	t.Helper()
	output, code := s.provision(t, slug, "--admin-password", orgTemporaryPassword)
	require.Equal(t, 0, code, output)
	email := "admin@" + slug + ".test"
	admin := s.asSession(s.settle(t, slug, email, orgTemporaryPassword))
	return s.sceneOf(t, slug, admin, email)
}

func (s *orgServer) populate(t *testing.T, scene *orgScene) {
	t.Helper()
	slug := scene.slug
	ingest := sender{api: s.api, token: scene.adminToken}
	runID, err := ingest.open(scene.project.ID, slug+"-commit-1", "")
	require.NoError(t, err)
	scene.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/casefiles/" + runID + "/source",
		fmt.Sprintf(`{"files":[{"path":"a.go","content":"package a // %s-source-line"}]}`, slug)})
	evidence := fmt.Sprintf(`{"subtype":"code_quality","source":"lint","collected_at":"2026-01-01T00:00:00Z","findings":[{"tool":"t","rule_id":"%s-rule","severity":"note","file_path":"%s-file.go","line":1,"message":"%s-finding-message","fingerprint":"%s-fingerprint"}]}`, slug, slug, slug, slug)
	require.NoError(t, ingest.send(runID, evidence))
	scene.runID = runID

	open, err := ingest.open(scene.project.ID, slug+"-commit-2", "")
	require.NoError(t, err)
	require.NoError(t, ingest.add(open, findingsEvidence(slug+"-open-fingerprint")))
	scene.openRunID = open

	body := scene.admin.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/projects/" + scene.project.Key + "/pleadings",
		fmt.Sprintf(`{"number":1,"title":"%s-pleading","petitioner":"p","source_branch":"feature","target_branch":"main","commit_sha":"%s-commit-1","run_branch":"main"}`, slug, slug)})
	var filed struct {
		ID string `json:"pleading_id"`
	}
	require.NoError(t, json.Unmarshal(body, &filed))
	scene.pleadingID = filed.ID

	scene.space = slug + "-space"
	scene.admin.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/gavelspaces", fmt.Sprintf(`{"name":%q}`, scene.space)})
	scene.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/gavelspaces/" + scene.space + "/projects", fmt.Sprintf(`{"project_id":%q}`, scene.project.ID)})
}

func startOrgServer(t *testing.T) (*orgServer, *orgScene, *orgScene) {
	t.Helper()
	dsn, db := ownDatabase(t, "organizations")
	port := freePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	logs := &lockedBuffer{}
	cmd := exec.Command(serverBinary(t), "serve")
	cmd.Env = []string{
		"GAVEL_DATABASE_URL=" + dsn,
		"GAVEL_ADDR=" + addr,
		"GAVEL_SECURE_COOKIES=false",
		"GAVEL_ADMIN_PASSWORD=" + orgBootstrapPassword,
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
	}, 30*time.Second, 50*time.Millisecond, "the server answers /health")

	s := &orgServer{tokensServer{api: url + "/api/v1", url: url, dsn: dsn, db: db, log: logs}}
	first := s.asSession(s.settle(t, "default", "admin@gavel.local", orgBootstrapPassword))
	a := s.sceneOf(t, "default", first, "admin@gavel.local")
	b := s.newOrganization(t, "globex")
	s.addMember(t, a)
	s.addMember(t, b)
	s.addPerson(t, b.admin, "globex", "viewer@globex.test", "viewer", orgTemporaryPassword)
	s.populate(t, a)
	s.populate(t, b)
	return s, a, b
}

func (s *orgServer) suspend(t *testing.T, slug string) {
	t.Helper()
	output, code := s.operator(t, "tenant", "suspend", "--slug", slug)
	require.Equal(t, 0, code, output)
}

func (s *orgServer) activate(t *testing.T, slug string) {
	t.Helper()
	output, code := s.operator(t, "tenant", "activate", "--slug", slug)
	require.Equal(t, 0, code, output)
}

func (s *orgServer) attackers(a *orgScene) []caller {
	return []caller{a.admin, s.asToken(a.adminToken)}
}

func orgAllStatus(t *testing.T, who []caller, want int, requests ...apiRequest) {
	t.Helper()
	for _, c := range who {
		for _, r := range requests {
			status, body := c.send(t, r)
			assert.Equal(t, want, status, "%s %s: %s", r.method, r.path, body)
		}
	}
}

func orgMessage(t *testing.T, body []byte) string {
	t.Helper()
	var problem struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
	}
	require.NoError(t, json.Unmarshal(body, &problem), string(body))
	return problem.Title + " " + problem.Detail
}

func (s *orgServer) watchOf(b *orgScene) []string {
	return []string{
		"/projects", "/projects/" + b.project.Key, "/projects/" + b.project.Key + "/casefiles",
		"/projects/" + b.project.Key + "/baseline", "/projects/" + b.project.Key + "/pleadings",
		"/casefiles/" + b.runID, "/casefiles/" + b.openRunID, "/casefiles/" + b.runID + "/source?path=a.go",
		"/gavelspaces", "/gavelspaces/" + b.space, "/findings", "/pleadings", "/pleadings/" + b.pleadingID,
		"/admin/users", "/admin/users/" + b.member.ID + "/tokens",
	}
}

func (s *orgServer) rowCounts(t *testing.T) map[string]int {
	t.Helper()
	ctx := context.Background()
	tables, err := s.db.QueryContext(ctx, "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND table_name <> 'iam_sessions'")
	require.NoError(t, err)
	var names []string
	for tables.Next() {
		var name string
		require.NoError(t, tables.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, tables.Err())
	require.NoError(t, tables.Close())
	counts := map[string]int{}
	for _, name := range names {
		var count int
		require.NoError(t, s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM %q", name)).Scan(&count), name)
		counts[name] = count
	}
	return counts
}

func (s *orgServer) bare(t *testing.T, slug, adminEmail string) *orgScene {
	t.Helper()
	output, code := s.operator(t, "tenant", "provision", "--slug", slug, "--display-name", slug, "--admin-email", adminEmail, "--admin-password", orgTemporaryPassword)
	require.Equal(t, 0, code, output)
	admin := s.asSession(s.settle(t, slug, adminEmail, orgTemporaryPassword))
	scene := &orgScene{slug: slug, adminEmail: adminEmail, admin: admin}
	scene.adminToken = s.mint(t, admin, []string{"read", "ingest", "project_sync", "admin"}, 0).Token
	return scene
}

func (s *orgServer) dupProject(t *testing.T, scene *orgScene, key, commit string, fingerprints ...string) projectOnServer {
	t.Helper()
	project := createProject(t, s.url, scene.admin.cookie, key)
	ingest := sender{api: s.api, token: scene.adminToken}
	_, err := ingest.run(project.ID, commit, "", findingsEvidence(fingerprints...))
	require.NoError(t, err)
	return project
}

func (s *orgServer) dupPleading(t *testing.T, scene *orgScene, key string, want int, title, commit string) {
	t.Helper()
	scene.admin.expect(t, want, apiRequest{http.MethodPost, "/projects/" + key + "/pleadings",
		fmt.Sprintf(`{"number":1,"title":%q,"petitioner":"p","source_branch":"feature","target_branch":"main","commit_sha":%q,"run_branch":"main"}`, title, commit)})
}

func (s *orgServer) dupSpace(t *testing.T, scene *orgScene, name string, projectIDs ...string) {
	t.Helper()
	scene.admin.send(t, apiRequest{http.MethodDelete, "/gavelspaces/" + name, ""})
	scene.admin.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/gavelspaces", fmt.Sprintf(`{"name":%q}`, name)})
	for _, id := range projectIDs {
		scene.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/gavelspaces/" + name + "/projects", fmt.Sprintf(`{"project_id":%q}`, id)})
	}
}

func (s *orgServer) listing(t *testing.T, scene *orgScene, path string) (items int, total *int) {
	t.Helper()
	var page struct {
		Items []json.RawMessage `json:"items"`
		Total *int              `json:"total"`
	}
	require.NoError(t, json.Unmarshal(scene.admin.expect(t, http.StatusOK, get(path)), &page), path)
	return len(page.Items), page.Total
}

func (s *orgServer) myID(t *testing.T, scene *orgScene) string {
	t.Helper()
	var me struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(scene.admin.expect(t, http.StatusOK, get("/me")), &me))
	return me.ID
}

func (s *orgServer) peopleOf(t *testing.T, scene *orgScene) map[string]string {
	t.Helper()
	var page struct {
		Items []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(scene.admin.expect(t, http.StatusOK, get("/admin/users?limit=100")), &page))
	people := map[string]string{}
	for _, item := range page.Items {
		people[item.Email] = item.ID
	}
	return people
}

var orgGeneratedPassword = regexp.MustCompile(`admin_password=(\S+)`)

func TestServer_OrganizationsPromises(t *testing.T) {
	s, a, b := startOrgServer(t)
	forbidden := []string{"globex", b.project.ID, b.runID, b.openRunID, b.pleadingID, b.member.ID, b.adminTokenID, b.memberToken.ID, b.tenantID}
	reach := func(t *testing.T, body []byte) {
		t.Helper()
		for _, word := range forbidden {
			assert.NotContains(t, string(body), word)
		}
	}
	keyOfB := b.project.Key
	attackers := s.attackers(a)

	t.Run("organizations-01", func(t *testing.T) {
		lists := map[string]string{
			"/projects":    keyOfB,
			"/gavelspaces": b.space,
			"/findings":    "globex-finding-message",
			"/pleadings":   "globex-pleading",
			"/admin/users": "viewer@globex.test",
			"/me/tokens":   b.adminTokenID,
		}
		ownOf := map[string]string{
			"/projects":    a.project.Key,
			"/gavelspaces": a.space,
			"/findings":    "default-finding-message",
			"/pleadings":   "default-pleading",
			"/admin/users": "member@default.test",
			"/me/tokens":   a.adminTokenID,
		}
		for path, ofB := range lists {
			seenByB := b.admin.expect(t, http.StatusOK, get(path))
			require.Contains(t, string(seenByB), ofB, "B has it: %s", path)
			for _, who := range attackers[:1] {
				seen := who.expect(t, http.StatusOK, get(path))
				reach(t, seen)
				require.Contains(t, string(seen), ownOf[path], path)
			}
		}
		reader := s.asToken(a.readToken)
		for path := range lists {
			if path != "/me/tokens" && path != "/admin/users" {
				reach(t, reader.expect(t, http.StatusOK, get(path)))
			}
		}
		var users struct {
			Items []struct {
				Email string `json:"email"`
			} `json:"items"`
			Total int `json:"total"`
		}
		require.NoError(t, json.Unmarshal(a.admin.expect(t, http.StatusOK, get("/admin/users")), &users))
		assert.Equal(t, len(users.Items), users.Total, "the total counts only the people that A lists")
		for _, item := range users.Items {
			assert.NotContains(t, item.Email, "globex")
		}
		var usersOfB struct {
			Total int `json:"total"`
		}
		require.NoError(t, json.Unmarshal(b.admin.expect(t, http.StatusOK, get("/admin/users")), &usersOfB))
		assert.GreaterOrEqual(t, usersOfB.Total, 3)
	})

	t.Run("organizations-02", func(t *testing.T) {
		for _, q := range []string{keyOfB, "globex-commit-1", "globex-file.go", "globex-rule"} {
			var found struct {
				Results []json.RawMessage `json:"results"`
			}
			require.NoError(t, json.Unmarshal(b.admin.expect(t, http.StatusOK, get("/search?q="+q)), &found))
			require.NotEmpty(t, found.Results, "B finds %s", q)
			for _, who := range attackers {
				assert.JSONEq(t, `{"results":[]}`, string(who.expect(t, http.StatusOK, get("/search?q="+q))), q)
			}
		}
		var own struct {
			Results []json.RawMessage `json:"results"`
		}
		require.NoError(t, json.Unmarshal(a.admin.expect(t, http.StatusOK, get("/search?q="+a.project.Key)), &own))
		assert.NotEmpty(t, own.Results, "A finds what is its own")
	})

	t.Run("organizations-03", func(t *testing.T) {
		paths := []string{"", "/casefiles", "/baseline", "/pleadings"}
		for _, suffix := range paths {
			path := "/projects/" + keyOfB + suffix
			b.admin.expect(t, http.StatusOK, get(path))
			a.admin.expect(t, http.StatusOK, get("/projects/"+a.project.Key+suffix))
			orgAllStatus(t, attackers, http.StatusNotFound, get(path))
		}
	})

	t.Run("organizations-04", func(t *testing.T) {
		paths := []string{"/casefiles/" + b.runID, "/casefiles/" + b.openRunID, "/casefiles/" + b.runID + "/source?path=a.go"}
		seen := b.admin.expect(t, http.StatusOK, get(paths[2]))
		require.Contains(t, string(seen), "globex-source-line")
		b.admin.expect(t, http.StatusOK, get(paths[0]))
		b.admin.expect(t, http.StatusOK, get(paths[1]))
		a.admin.expect(t, http.StatusOK, get("/casefiles/"+a.runID))
		for _, who := range attackers {
			for _, path := range paths {
				status, body := who.send(t, get(path))
				assert.Equal(t, http.StatusNotFound, status, path)
				assert.NotContains(t, string(body), "globex-source-line")
				assert.NotContains(t, string(body), "package a")
			}
		}
	})

	t.Run("organizations-05", func(t *testing.T) {
		b.admin.expect(t, http.StatusOK, get("/pleadings/"+b.pleadingID))
		a.admin.expect(t, http.StatusOK, get("/pleadings/"+a.pleadingID))
		orgAllStatus(t, attackers, http.StatusNotFound, get("/pleadings/"+b.pleadingID))
	})

	t.Run("organizations-06", func(t *testing.T) {
		filters := []string{
			"/findings?project_id=" + b.project.ID,
			"/findings?casefile_id=" + b.runID,
			"/findings?gavelspace=" + b.space,
			"/findings/history?gavelspace=" + b.space,
			"/casefiles?project_id=" + b.project.ID,
			"/pleadings?project_id=" + b.project.ID,
			"/pleadings?gavelspace=" + b.space,
		}
		own := []string{
			"/findings?project_id=" + a.project.ID,
			"/findings?casefile_id=" + a.runID,
			"/findings?gavelspace=" + a.space,
			"/findings/history?gavelspace=" + a.space,
			"/casefiles?project_id=" + a.project.ID,
			"/pleadings?project_id=" + a.project.ID,
			"/pleadings?gavelspace=" + a.space,
		}
		for index, path := range filters {
			b.admin.expect(t, http.StatusOK, get(path))
			a.admin.expect(t, http.StatusOK, get(own[index]))
			orgAllStatus(t, attackers, http.StatusNotFound, get(path))
		}
	})

	t.Run("organizations-07", func(t *testing.T) {
		rule := `{"rules":[{"subtype":"code_quality","strategy":{"type":"zero_tolerance"}}]}`
		sandbox := createProject(t, s.url, a.admin.cookie, "default-sandbox-07")
		writes := func(key string) []apiRequest {
			return []apiRequest{
				{http.MethodPost, "/projects/" + key + "/quality-gate", rule},
				{http.MethodPut, "/projects/" + key + "/quality-gate", rule},
				{http.MethodPut, "/projects/" + key + "/default-branch", `{"default_branch":"trunk"}`},
				{http.MethodPut, "/projects/" + key + "/languages", `{"languages":["go"]}`},
			}
		}
		paths := []string{"/projects", "/projects/" + keyOfB}
		before := s.snapshot(t, b.admin, paths...)
		own := a.admin
		for _, r := range writes(sandbox.Key) {
			status, body := own.send(t, r)
			require.Contains(t, []int{http.StatusNoContent, http.StatusCreated}, status, "A may do it on its own project: %s %s: %s", r.method, r.path, body)
		}
		for _, r := range writes(keyOfB) {
			orgAllStatus(t, attackers, http.StatusNotFound, r)
		}
		assert.Equal(t, before, s.snapshot(t, b.admin, paths...))
	})

	t.Run("organizations-08", func(t *testing.T) {
		sandbox := createProject(t, s.url, a.admin.cookie, "default-sandbox-08")
		paths := []string{"/projects/" + keyOfB + "/casefiles", "/projects/" + keyOfB + "/pleadings", "/casefiles?project_id=" + b.project.ID}
		before := s.snapshot(t, b.admin, paths...)
		open := func(id string) apiRequest {
			return apiRequest{http.MethodPost, "/casefiles", fmt.Sprintf(`{"project_id":%q,"commit_sha":"org-08-commit","branch":"main"}`, id)}
		}
		pleading := func(key, commit string, number int) apiRequest {
			return apiRequest{http.MethodPost, "/projects/" + key + "/pleadings",
				fmt.Sprintf(`{"number":%d,"title":"t","petitioner":"p","source_branch":"feature","target_branch":"main","commit_sha":%q,"run_branch":"main"}`, number, commit)}
		}
		ingest := s.asToken(a.adminToken)
		ingest.expect(t, http.StatusCreated, open(sandbox.ID))
		ingest.expect(t, http.StatusCreated, pleading(a.project.Key, "default-commit-1", 8))
		orgAllStatus(t, attackers, http.StatusNotFound, open(b.project.ID), pleading(keyOfB, "globex-commit-1", 8))
		assert.Equal(t, before, s.snapshot(t, b.admin, paths...))
	})

	t.Run("organizations-09", func(t *testing.T) {
		sandbox := createProject(t, s.url, a.admin.cookie, "default-sandbox-09")
		own := sender{api: s.api, token: a.adminToken}
		ownRun, err := own.open(sandbox.ID, "org-09-commit", "")
		require.NoError(t, err)
		requests := func(id string) []apiRequest {
			return []apiRequest{
				{http.MethodPost, "/casefiles/" + id + "/evidence", findingsEvidence("org-09-intruder")},
				{http.MethodPost, "/casefiles/" + id + "/source", `{"files":[{"path":"intruder.go","content":"package intruder"}]}`},
				{http.MethodPost, "/casefiles/" + id + "/finalize", `{"tests":"passed"}`},
			}
		}
		paths := []string{"/casefiles/" + b.openRunID, "/casefiles/" + b.openRunID + "/source?path=a.go", "/projects/" + keyOfB + "/casefiles", "/findings"}
		before := s.snapshot(t, b.admin, paths[:1]...)
		beforeAll := s.snapshot(t, b.admin, paths[2:]...)
		own1 := requests(ownRun)
		a.admin.expect(t, http.StatusCreated, own1[0])
		a.admin.expect(t, http.StatusNoContent, own1[1])
		a.admin.expect(t, http.StatusOK, own1[2])
		for _, r := range requests(b.openRunID) {
			orgAllStatus(t, attackers, http.StatusNotFound, r)
		}
		assert.Equal(t, before, s.snapshot(t, b.admin, paths[:1]...))
		assert.Equal(t, beforeAll, s.snapshot(t, b.admin, paths[2:]...))
	})

	t.Run("organizations-10", func(t *testing.T) {
		own := createProject(t, s.url, a.admin.cookie, "default-sandbox-10")
		name := "default-space-10"
		a.admin.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/gavelspaces", fmt.Sprintf(`{"name":%q}`, name)})
		a.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/gavelspaces/" + name + "/projects", fmt.Sprintf(`{"project_id":%q}`, own.ID)})
		before := s.snapshot(t, b.admin, "/gavelspaces", "/gavelspaces/"+b.space)
		beforeA := s.snapshot(t, a.admin, "/gavelspaces/"+name)
		require.NotContains(t, beforeA, "globex")
		a.admin.expect(t, http.StatusOK, apiRequest{http.MethodPost, "/gavelspaces/" + name + "/declaration", fmt.Sprintf(`{"project_keys":[%q]}`, own.Key)})
		beforeA = s.snapshot(t, a.admin, "/gavelspaces/"+name)
		orgAllStatus(t, attackers, http.StatusNotFound,
			apiRequest{http.MethodPost, "/gavelspaces/" + name + "/projects", fmt.Sprintf(`{"project_id":%q}`, b.project.ID)},
			apiRequest{http.MethodPost, "/gavelspaces/" + name + "/declaration", fmt.Sprintf(`{"project_keys":[%q]}`, keyOfB)},
			apiRequest{http.MethodPost, "/gavelspaces/" + name + "/declaration", fmt.Sprintf(`{"project_keys":[%q,%q]}`, own.Key, keyOfB)},
		)
		assert.Equal(t, beforeA, s.snapshot(t, a.admin, "/gavelspaces/"+name))
		assert.Equal(t, before, s.snapshot(t, b.admin, "/gavelspaces", "/gavelspaces/"+b.space))
	})

	t.Run("organizations-11", func(t *testing.T) {
		own := createProject(t, s.url, a.admin.cookie, "default-sandbox-11")
		name := "default-space-11"
		a.admin.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/gavelspaces", fmt.Sprintf(`{"name":%q}`, name)})
		a.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/gavelspaces/" + name + "/projects", fmt.Sprintf(`{"project_id":%q}`, own.ID)})
		a.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodDelete, "/gavelspaces/" + name + "/projects/" + own.ID, ""})
		a.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodDelete, "/gavelspaces/" + name, ""})
		watch := []string{"/gavelspaces", "/gavelspaces/" + b.space, "/findings?gavelspace=" + b.space}
		before := s.snapshot(t, b.admin, watch...)
		require.Contains(t, before, b.project.Key)
		orgAllStatus(t, attackers, http.StatusNotFound,
			get("/gavelspaces/"+b.space),
			apiRequest{method: http.MethodDelete, path: "/gavelspaces/" + b.space + "/projects/" + b.project.ID},
			apiRequest{method: http.MethodDelete, path: "/gavelspaces/" + b.space},
		)
		assert.Equal(t, before, s.snapshot(t, b.admin, watch...))
	})

	t.Run("organizations-12", func(t *testing.T) {
		spare := s.addPerson(t, a.admin, "default", "spare-12@default.test", "maintainer", orgTemporaryPassword)
		changed := a.admin.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + spare.ID, `{"role":"viewer"}`})
		require.Contains(t, string(changed), `"viewer"`)
		before := s.snapshot(t, b.admin, "/admin/users")
		require.Contains(t, before, `"maintainer"`)
		for _, who := range attackers {
			for _, patch := range []string{`{"role":"viewer"}`, `{"is_active":false}`, `{"role":"admin"}`} {
				status, body := who.send(t, apiRequest{http.MethodPatch, "/admin/users/" + b.member.ID, patch})
				assert.Equal(t, http.StatusNotFound, status, patch)
				assert.Contains(t, orgMessage(t, body), "user not found")
			}
		}
		assert.Equal(t, before, s.snapshot(t, b.admin, "/admin/users"))
		assert.Equal(t, http.StatusOK, s.asSession(b.member.Session).status(t, get("/me")))
		var me struct {
			Role string `json:"role"`
		}
		require.NoError(t, json.Unmarshal(s.asSession(b.member.Session).expect(t, http.StatusOK, get("/me")), &me))
		assert.Equal(t, "maintainer", me.Role)
	})

	t.Run("organizations-13", func(t *testing.T) {
		spare := s.addPerson(t, a.admin, "default", "spare-13@default.test", "viewer", orgTemporaryPassword)
		a.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/admin/users/" + spare.ID + "/password", `{"password":"org-replaced-pass-1!"}`})
		status, _, _ := s.signIn(t, "default", spare.Email, "org-replaced-pass-1!")
		require.Equal(t, http.StatusOK, status, "an administrator gives a password to their own people")
		for _, who := range attackers {
			status, body := who.send(t, apiRequest{http.MethodPost, "/admin/users/" + b.member.ID + "/password", `{"password":"org-intruder-pass-1!"}`})
			assert.Equal(t, http.StatusNotFound, status)
			assert.Contains(t, orgMessage(t, body), "member not found")
		}
		status, _, _ = s.signIn(t, "globex", b.member.Email, orgSettledPassword)
		assert.Equal(t, http.StatusOK, status, "the old password of the person of B still enters")
		status, _, _ = s.signIn(t, "globex", b.member.Email, "org-intruder-pass-1!")
		assert.Equal(t, http.StatusUnauthorized, status)
		assert.Equal(t, http.StatusOK, s.asSession(b.member.Session).status(t, get("/me")))
	})

	t.Run("organizations-14", func(t *testing.T) {
		minted := s.mint(t, a.admin, []string{"read"}, 0)
		seen := a.admin.expect(t, http.StatusOK, get("/admin/users/"+a.member.ID+"/tokens"))
		require.Contains(t, string(seen), a.memberToken.ID)
		seenB := b.admin.expect(t, http.StatusOK, get("/admin/users/"+b.member.ID+"/tokens"))
		require.Contains(t, string(seenB), b.memberToken.ID)
		a.admin.expect(t, http.StatusNoContent, apiRequest{method: http.MethodDelete, path: "/me/tokens/" + minted.ID})
		before := s.snapshot(t, b.admin, "/admin/users/"+b.member.ID+"/tokens")
		for _, who := range attackers {
			orgAllStatus(t, []caller{who}, http.StatusNotFound,
				get("/admin/users/"+b.member.ID+"/tokens"),
				apiRequest{method: http.MethodDelete, path: "/admin/users/" + b.member.ID + "/tokens"},
				apiRequest{method: http.MethodDelete, path: "/me/tokens/" + b.memberToken.ID},
			)
		}
		assert.Equal(t, before, s.snapshot(t, b.admin, "/admin/users/"+b.member.ID+"/tokens"))
		assert.Equal(t, http.StatusOK, s.works(t, b.memberToken.Token))
	})

	t.Run("organizations-15", func(t *testing.T) {
		email := "ana@x.test"
		passwordOfA, passwordOfB := "org-ana-of-a-pass-1!", "org-ana-of-b-pass-1!"
		s.addPerson(t, a.admin, "default", email, "viewer", passwordOfA)
		s.addPerson(t, b.admin, "globex", email, "viewer", passwordOfB)
		status, cookieA, _ := s.signIn(t, "default", email, passwordOfA)
		require.Equal(t, http.StatusOK, status)
		status, cookieB, _ := s.signIn(t, "globex", email, passwordOfB)
		require.Equal(t, http.StatusOK, status)
		status, noCookie, _ := s.signIn(t, "globex", email, passwordOfA)
		assert.Equal(t, http.StatusUnauthorized, status)
		assert.Nil(t, noCookie)
		status, noCookie, _ = s.signIn(t, "default", email, passwordOfB)
		assert.Equal(t, http.StatusUnauthorized, status)
		assert.Nil(t, noCookie)

		changed, body := sendJSON(t, http.MethodPost, s.api+"/me/password",
			fmt.Sprintf(`{"current_password":%q,"new_password":"org-ana-changed-pass-1!"}`, passwordOfA), cookieA, "")
		require.Equal(t, http.StatusNoContent, changed, string(body))
		status, _, _ = s.signIn(t, "default", email, passwordOfA)
		assert.Equal(t, http.StatusUnauthorized, status, "the old password of A no longer enters")
		status, _, _ = s.signIn(t, "globex", email, passwordOfB)
		assert.Equal(t, http.StatusOK, status, "the password of B is as it was")
		assert.Equal(t, http.StatusOK, s.asSession(cookieB).status(t, get("/me")))
	})

	t.Run("organizations-16", func(t *testing.T) {
		extra := fmt.Sprintf(`"tenant_id":%q,"tenant":"globex","organization_id":%q`, b.tenantID, b.tenantID)
		before := s.snapshot(t, b.admin, "/projects", "/gavelspaces", "/admin/users")
		for _, who := range attackers {
			suffix := fmt.Sprintf("%t", who.bearer != "")
			who.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/projects", fmt.Sprintf(`{"key":"org-16-%s","name":"org-16-%s","target_pattern":"//...",%s}`, suffix, suffix, extra)})
			who.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/gavelspaces", fmt.Sprintf(`{"name":"org-16-%s",%s}`, suffix, extra)})
			who.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/admin/users", fmt.Sprintf(`{"email":"org-16-%s@default.test","display_name":"x","password":%q,"role":"viewer",%s}`, suffix, orgTemporaryPassword, extra)})
		}
		assert.Equal(t, before, s.snapshot(t, b.admin, "/projects", "/gavelspaces", "/admin/users"))
		for _, path := range []string{"/projects", "/gavelspaces", "/admin/users"} {
			seen := a.admin.expect(t, http.StatusOK, get(path+"?limit=200"))
			assert.Contains(t, string(seen), "org-16-", path)
		}
	})

	t.Run("organizations-24", func(t *testing.T) {
		before := s.snapshot(t, b.admin, "/admin/users", "/projects")
		a.admin.expect(t, http.StatusOK, get("/projects"))
		for _, path := range []string{"/tenants", "/organizations", "/admin/tenants", "/admin/organizations"} {
			for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodPut} {
				for _, who := range attackers {
					status, _ := who.send(t, apiRequest{method, path, `{"slug":"newco","display_name":"newco","admin_email":"admin@newco.test","admin_password":"org-newco-pass-1!"}`})
					assert.Equal(t, http.StatusNotFound, status, "%s %s", method, path)
				}
			}
		}
		for _, r := range []apiRequest{{http.MethodPatch, "/tenants/globex", `{"status":"suspended"}`}, {method: http.MethodDelete, path: "/tenants/globex"}} {
			orgAllStatus(t, attackers, http.StatusNotFound, r)
		}
		status, _, _ := s.signIn(t, "newco", "admin@newco.test", "org-newco-pass-1!")
		assert.Equal(t, http.StatusUnauthorized, status, "no organization was created")
		status, _, _ = s.signIn(t, "globex", b.adminEmail, orgSettledPassword)
		assert.Equal(t, http.StatusOK, status, "globex was not suspended")
		assert.Equal(t, before, s.snapshot(t, b.admin, "/admin/users", "/projects"))
	})

	t.Run("organizations-25", func(t *testing.T) {
		for _, org := range []*orgScene{a, b} {
			before := s.snapshot(t, org.admin, "/admin/users")
			output, code := s.provision(t, org.slug, "--admin-password", "org-usurper-pass-1!")
			assert.NotEqual(t, 0, code, output)
			assert.Contains(t, output, "slug already taken")
			other := "other@" + org.slug + ".test"
			output, code = s.operator(t, "tenant", "provision", "--slug", org.slug, "--display-name", "x", "--admin-email", other, "--admin-password", "org-usurper-pass-1!")
			assert.NotEqual(t, 0, code, output)
			assert.Equal(t, before, s.snapshot(t, org.admin, "/admin/users"))
			assert.NotContains(t, before, other)
			status, _, _ := s.signIn(t, org.slug, other, "org-usurper-pass-1!")
			assert.Equal(t, http.StatusUnauthorized, status)
			status, _, _ = s.signIn(t, org.slug, org.adminEmail, "org-usurper-pass-1!")
			assert.Equal(t, http.StatusUnauthorized, status)
			status, _, _ = s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
			assert.Equal(t, http.StatusOK, status, "the administrator enters as before")
		}
	})

	t.Run("organizations-26 and organizations-27", func(t *testing.T) {
		output, code := s.provision(t, "org-26", "--admin-password", orgTemporaryPassword)
		require.Equal(t, 0, code, output)
		status, cookie, _ := s.signIn(t, "org-26", "admin@org-26.test", orgTemporaryPassword)
		require.Equal(t, http.StatusOK, status)
		var me struct {
			Role               string `json:"role"`
			MustChangePassword bool   `json:"must_change_password"`
		}
		session := s.asSession(cookie)
		require.NoError(t, json.Unmarshal(session.expect(t, http.StatusOK, get("/me")), &me))
		assert.Equal(t, "admin", me.Role)
		assert.True(t, me.MustChangePassword)
		session.expect(t, http.StatusForbidden, get("/projects"))
		status, _, _ = s.signIn(t, "default", "admin@org-26.test", orgTemporaryPassword)
		assert.Equal(t, http.StatusUnauthorized, status, "the administrator belongs to its organization only")

		generated, code := s.provision(t, "org-27")
		require.Equal(t, 0, code, generated)
		found := orgGeneratedPassword.FindStringSubmatch(generated)
		require.Len(t, found, 2, generated)
		status, cookie, _ = s.signIn(t, "org-27", "admin@org-27.test", found[1])
		require.Equal(t, http.StatusOK, status)
		generatedSession := s.asSession(cookie)
		require.NoError(t, json.Unmarshal(generatedSession.expect(t, http.StatusOK, get("/me")), &me))
		assert.True(t, me.MustChangePassword)
		generatedSession.expect(t, http.StatusForbidden, get("/projects"))

		settled := s.asSession(s.settle(t, "org-27", "admin@org-27.test", found[1]))
		settled.expect(t, http.StatusOK, get("/projects"))
	})

	t.Run("organizations-17", func(t *testing.T) {
		org := s.newOrganization(t, "org-17")
		status, cookie, _ := s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
		require.Equal(t, http.StatusOK, status)
		require.NotNil(t, cookie)
		s.suspend(t, org.slug)
		status, cookie, body := s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
		assert.Equal(t, http.StatusUnauthorized, status, string(body))
		assert.Nil(t, cookie)
		status, _, wrong := s.signIn(t, org.slug, org.adminEmail, "org-wrong-pass-1!")
		assert.Equal(t, http.StatusUnauthorized, status)
		assert.Equal(t, string(wrong), string(body), "it says what it says of a wrong password")
	})

	t.Run("organizations-18", func(t *testing.T) {
		org := s.newOrganization(t, "org-18")
		person := s.addPerson(t, org.admin, org.slug, "second@org-18.test", "viewer", orgTemporaryPassword)
		second := s.asSession(s.settle(t, org.slug, person.Email, orgTemporaryPassword))
		org.admin.expect(t, http.StatusOK, get("/me"))
		second.expect(t, http.StatusOK, get("/me"))
		s.suspend(t, org.slug)
		org.admin.expect(t, http.StatusUnauthorized, get("/me"))
		second.expect(t, http.StatusUnauthorized, get("/projects"))
	})

	t.Run("organizations-19", func(t *testing.T) {
		org := s.newOrganization(t, "org-19")
		open := apiRequest{http.MethodPost, "/casefiles", fmt.Sprintf(`{"project_id":%q,"commit_sha":"org-19-commit","branch":"main"}`, org.project.ID)}
		tokens := []caller{s.asToken(org.adminToken), s.asToken(org.readToken)}
		for _, token := range tokens {
			token.expect(t, http.StatusOK, get("/me"))
			token.expect(t, http.StatusOK, get("/projects"))
		}
		s.asToken(org.adminToken).expect(t, http.StatusCreated, open)
		s.suspend(t, org.slug)
		for _, token := range tokens {
			token.expect(t, http.StatusUnauthorized, get("/me"))
			token.expect(t, http.StatusUnauthorized, get("/projects"))
		}
		s.asToken(org.adminToken).expect(t, http.StatusUnauthorized, open)
	})

	t.Run("organizations-20", func(t *testing.T) {
		closed := s.newOrganization(t, "org-20-closed")
		open := s.newOrganization(t, "org-20-open")
		openMember := s.asToken(open.readToken)
		openMember.expect(t, http.StatusOK, get("/me"))
		s.suspend(t, closed.slug)
		closed.admin.expect(t, http.StatusUnauthorized, get("/me"))
		s.asToken(closed.readToken).expect(t, http.StatusUnauthorized, get("/me"))
		open.admin.expect(t, http.StatusOK, get("/me"))
		openMember.expect(t, http.StatusOK, get("/me"))
		status, _, _ := s.signIn(t, open.slug, open.adminEmail, orgSettledPassword)
		assert.Equal(t, http.StatusOK, status)
		a.admin.expect(t, http.StatusOK, get("/me"))
		b.admin.expect(t, http.StatusOK, get("/me"))
	})

	t.Run("organizations-21", func(t *testing.T) {
		org := s.newOrganization(t, "org-21")
		org.admin.expect(t, http.StatusOK, get("/me"))
		s.suspend(t, org.slug)
		s.activate(t, org.slug)
		org.admin.expect(t, http.StatusUnauthorized, get("/me"))
		status, cookie, _ := s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
		require.Equal(t, http.StatusOK, status)
		s.asSession(cookie).expect(t, http.StatusOK, get("/me"))
		org.admin.expect(t, http.StatusUnauthorized, get("/me"))
	})

	t.Run("organizations-22", func(t *testing.T) {
		org := s.newOrganization(t, "org-22")
		leaving := s.addPerson(t, org.admin, org.slug, "leaving@org-22.test", "maintainer", orgTemporaryPassword)
		staying := s.addPerson(t, org.admin, org.slug, "staying@org-22.test", "maintainer", orgTemporaryPassword)
		leavingSession := s.asSession(s.settle(t, org.slug, leaving.Email, orgTemporaryPassword))
		stayingSession := s.asSession(s.settle(t, org.slug, staying.Email, orgTemporaryPassword))
		leavingToken := s.mint(t, leavingSession, []string{"read"}, 0)
		stayingToken := s.mint(t, stayingSession, []string{"read"}, 0)
		revoked := s.mint(t, stayingSession, []string{"read"}, 0)
		require.Equal(t, http.StatusOK, s.works(t, leavingToken.Token))
		require.Equal(t, http.StatusOK, s.works(t, revoked.Token))
		org.admin.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + leaving.ID, `{"is_active":false}`})
		stayingSession.expect(t, http.StatusNoContent, apiRequest{method: http.MethodDelete, path: "/me/tokens/" + revoked.ID})
		require.Equal(t, http.StatusUnauthorized, s.works(t, revoked.Token))
		s.suspend(t, org.slug)
		s.activate(t, org.slug)
		status, _, _ := s.signIn(t, org.slug, leaving.Email, orgSettledPassword)
		assert.Equal(t, http.StatusUnauthorized, status)
		assert.Equal(t, http.StatusUnauthorized, s.works(t, leavingToken.Token))
		assert.Equal(t, http.StatusUnauthorized, s.works(t, revoked.Token))
		status, _, _ = s.signIn(t, org.slug, staying.Email, orgSettledPassword)
		assert.Equal(t, http.StatusOK, status)
		assert.Equal(t, http.StatusOK, s.works(t, stayingToken.Token))
	})

	t.Run("organizations-23", func(t *testing.T) {
		org := s.newOrganization(t, "org-23")
		s.addMember(t, org)
		s.populate(t, org)
		watch := s.watchOf(org)
		before := s.snapshot(t, org.admin, watch...)
		countsBefore := s.rowCounts(t)
		require.Positive(t, countsBefore["projects"])
		require.Positive(t, countsBefore["casefiles"])
		require.Positive(t, countsBefore["iam_users"])
		require.Positive(t, countsBefore["iam_api_tokens"])
		require.Positive(t, countsBefore["pleadings"])
		s.suspend(t, org.slug)
		s.activate(t, org.slug)
		status, cookie, _ := s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
		require.Equal(t, http.StatusOK, status)
		assert.Equal(t, before, s.snapshot(t, s.asSession(cookie), watch...))
		assert.Equal(t, countsBefore, s.rowCounts(t))
	})

	t.Run("organizations-28", func(t *testing.T) {
		ctx := context.Background()
		_, err := s.db.ExecContext(ctx, `CREATE OR REPLACE FUNCTION org_28_fail() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'org-28 fault'; END $$ LANGUAGE plpgsql`)
		require.NoError(t, err)
		_, err = s.db.ExecContext(ctx, `CREATE TRIGGER org_28_fail BEFORE INSERT ON authentication_password_credentials FOR EACH ROW EXECUTE FUNCTION org_28_fail()`)
		require.NoError(t, err)
		armed := true
		disarm := func() {
			if armed {
				_, dropErr := s.db.ExecContext(ctx, `DROP TRIGGER org_28_fail ON authentication_password_credentials`)
				require.NoError(t, dropErr)
				armed = false
			}
		}
		t.Cleanup(disarm)

		output, code := s.provision(t, "org-28", "--admin-password", orgTemporaryPassword)
		require.NotEqual(t, 0, code, output)
		status, _, _ := s.signIn(t, "org-28", "admin@org-28.test", orgTemporaryPassword)
		require.Equal(t, http.StatusUnauthorized, status, "the administrator has no password after the failure")
		disarm()

		output, code = s.provision(t, "org-28", "--admin-password", orgTemporaryPassword)
		require.Equal(t, 0, code, output)
		var tenants, admins int
		require.NoError(t, s.db.QueryRowContext(ctx, `SELECT count(*) FROM iam_tenants WHERE slug = $1`, "org-28").Scan(&tenants))
		require.NoError(t, s.db.QueryRowContext(ctx, `SELECT count(*) FROM iam_users WHERE email = $1`, "admin@org-28.test").Scan(&admins))
		assert.Equal(t, 1, tenants)
		assert.Equal(t, 1, admins)
		status, cookie, _ := s.signIn(t, "org-28", "admin@org-28.test", orgTemporaryPassword)
		require.Equal(t, http.StatusOK, status)
		s.asSession(cookie).expect(t, http.StatusForbidden, get("/projects"))
	})

	t.Run("organizations-29", func(t *testing.T) {
		org := s.newOrganization(t, "org-29")
		before := s.mint(t, org.admin, []string{"read"}, 0)
		require.Equal(t, http.StatusOK, s.works(t, before.Token))
		s.suspend(t, org.slug)
		status, _, _ := s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
		require.Equal(t, http.StatusUnauthorized, status)
		require.Equal(t, http.StatusUnauthorized, s.works(t, before.Token))
		s.activate(t, org.slug)
		status, cookie, _ := s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
		assert.Equal(t, http.StatusOK, status)
		s.asSession(cookie).expect(t, http.StatusOK, get("/me"))
		assert.Equal(t, http.StatusOK, s.works(t, before.Token))
	})

	t.Run("organizations-30", func(t *testing.T) {
		org := s.newOrganization(t, "org-30")
		for _, command := range []string{"suspend", "activate"} {
			output, code := s.operator(t, "tenant", command, "--slug", "org-30x")
			assert.NotEqual(t, 0, code, output)
			assert.Contains(t, output, "org-30x")
			assert.Contains(t, output, "not found")
		}
		org.admin.expect(t, http.StatusOK, get("/me"))
		status, _, _ := s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
		assert.Equal(t, http.StatusOK, status, "the typo closed nothing")
		s.suspend(t, org.slug)
		status, _, _ = s.signIn(t, org.slug, org.adminEmail, orgSettledPassword)
		assert.Equal(t, http.StatusUnauthorized, status, "the right slug does close it")
	})

	t.Run("organizations-01 with the same names and one organization with more", func(t *testing.T) {
		small := s.bare(t, "tot-small", "boss@tot.test")
		large := s.bare(t, "tot-large", "boss@tot.test")
		fill := func(scene *orgScene, count int) {
			for i := 1; i <= count; i++ {
				key := fmt.Sprintf("tot-%d", i)
				commit := fmt.Sprintf("tot-commit-%d", i)
				project := s.dupProject(t, scene, key, commit, fmt.Sprintf("tot-fp-%d", i))
				s.dupPleading(t, scene, key, http.StatusCreated, fmt.Sprintf("tot-title-%d", i), commit)
				s.dupSpace(t, scene, fmt.Sprintf("tot-space-%d", i), project.ID)
				s.addPerson(t, scene.admin, scene.slug, fmt.Sprintf("tot-person-%d@tot.test", i), "maintainer", orgTemporaryPassword)
			}
		}
		fill(large, 3)
		fill(small, 1)
		lists := []struct {
			path       string
			small, big int
		}{
			{"/projects", 1, 3}, {"/gavelspaces", 1, 3}, {"/admin/users", 2, 4},
			{"/casefiles?gavelspace=tot-space-1", 1, 1}, {"/findings", 1, 3}, {"/pleadings", 1, 3},
		}
		for _, list := range lists {
			for scene, want := range map[*orgScene]int{small: list.small, large: list.big} {
				items, total := s.listing(t, scene, list.path)
				assert.Equal(t, want, items, "%s of %s", list.path, scene.slug)
				if total != nil {
					assert.Equal(t, want, *total, "total of %s of %s", list.path, scene.slug)
				}
			}
		}
		nextOf := func(scene *orgScene, path string) *string {
			var page struct {
				NextCursor *string `json:"next_cursor"`
			}
			require.NoError(t, json.Unmarshal(scene.admin.expect(t, http.StatusOK, get(path+"?limit=1")), &page))
			return page.NextCursor
		}
		for _, path := range []string{"/projects", "/gavelspaces", "/findings", "/pleadings"} {
			assert.Nil(t, nextOf(small, path), "%s says that there is more than the one of the organization", path)
			assert.NotNil(t, nextOf(large, path), "%s of the organization with three", path)
		}
	})

	t.Run("organizations-12 the last administrator of an organization", func(t *testing.T) {
		solo := s.bare(t, "last-solo", "boss@last.test")
		many := s.bare(t, "last-many", "boss@last.test")
		s.addPerson(t, many.admin, many.slug, "second@last.test", "admin", orgTemporaryPassword)
		second := s.peopleOf(t, many)["second@last.test"]
		soloID := s.myID(t, solo)
		manyID := s.myID(t, many)

		for _, patch := range []string{`{"role":"viewer"}`, `{"is_active":false}`} {
			status, body := solo.admin.send(t, apiRequest{http.MethodPatch, "/admin/users/" + soloID, patch})
			assert.Equal(t, http.StatusConflict, status, "%s: %s", patch, body)
			assert.Contains(t, orgMessage(t, body), "without an administrator")
		}
		var me struct {
			Role string `json:"role"`
		}
		require.NoError(t, json.Unmarshal(solo.admin.expect(t, http.StatusOK, get("/me")), &me))
		assert.Equal(t, "admin", me.Role)
		code, _, body := s.signIn(t, solo.slug, solo.adminEmail, orgSettledPassword)
		assert.Equal(t, http.StatusOK, code, string(body))

		many.admin.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + second, `{"role":"viewer"}`})
		status, body := many.admin.send(t, apiRequest{http.MethodPatch, "/admin/users/" + manyID, `{"role":"viewer"}`})
		assert.Equal(t, http.StatusConflict, status, string(body))
		status, _ = many.admin.send(t, apiRequest{http.MethodPatch, "/admin/users/" + manyID, `{"is_active":false}`})
		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, http.StatusOK, many.admin.status(t, get("/me")))
	})

	t.Run("organizations-15 the same email changed and reset by the operator", func(t *testing.T) {
		p := s.bare(t, "mail-a", "boss-a@mail.test")
		q := s.bare(t, "mail-b", "boss-b@mail.test")
		add := func(scene *orgScene, email string) {
			s.addPerson(t, scene.admin, scene.slug, email, "maintainer", orgTemporaryPassword)
			s.settle(t, scene.slug, email, orgTemporaryPassword)
		}
		add(p, "first@mail.test")
		add(q, "first@mail.test")
		add(q, "second@mail.test")
		add(p, "second@mail.test")
		peopleP := s.peopleOf(t, p)
		peopleQ := s.peopleOf(t, q)
		require.Contains(t, peopleP, "first@mail.test")
		require.Contains(t, peopleQ, "first@mail.test")
		require.NotEqual(t, peopleP["first@mail.test"], peopleQ["first@mail.test"])

		output, code := s.operator(t, "user", "change-email", "--tenant", "mail-b", "--email", "first@mail.test", "--new-email", "moved@mail.test")
		require.Equal(t, 0, code, output)
		output, code = s.operator(t, "user", "set-password", "--tenant", "mail-b", "--email", "second@mail.test", "--password", "org-reset-pass-1!")
		require.Equal(t, 0, code, output)

		afterP := s.peopleOf(t, p)
		assert.Equal(t, peopleP, afterP, "nothing of A moved")
		afterQ := s.peopleOf(t, q)
		assert.NotContains(t, afterQ, "first@mail.test")
		assert.Equal(t, peopleQ["first@mail.test"], afterQ["moved@mail.test"])
		assert.Equal(t, peopleQ["second@mail.test"], afterQ["second@mail.test"])

		for _, email := range []string{"first@mail.test", "second@mail.test"} {
			status, cookie, body := s.signIn(t, "mail-a", email, orgSettledPassword)
			require.Equal(t, http.StatusOK, status, string(body))
			var me struct {
				MustChange bool `json:"must_change_password"`
			}
			require.NoError(t, json.Unmarshal(s.asSession(cookie).expect(t, http.StatusOK, get("/me")), &me))
			assert.False(t, me.MustChange, email)
		}
		status, _, body := s.signIn(t, "mail-b", "moved@mail.test", orgSettledPassword)
		assert.Equal(t, http.StatusOK, status, string(body))
		status, _, _ = s.signIn(t, "mail-b", "first@mail.test", orgSettledPassword)
		assert.Equal(t, http.StatusUnauthorized, status)
		status, _, _ = s.signIn(t, "mail-b", "second@mail.test", orgSettledPassword)
		assert.Equal(t, http.StatusUnauthorized, status, "the old password of the one that was reset")
		status, cookie, body := s.signIn(t, "mail-b", "second@mail.test", "org-reset-pass-1!")
		require.Equal(t, http.StatusOK, status, string(body))
		var reset struct {
			MustChange bool `json:"must_change_password"`
		}
		require.NoError(t, json.Unmarshal(s.asSession(cookie).expect(t, http.StatusOK, get("/me")), &reset))
		assert.True(t, reset.MustChange)
	})

	t.Run("organizations-11 the same name of gavelspace in two organizations", func(t *testing.T) {
		p := s.bare(t, "gs-a", "boss@gs.test")
		q := s.bare(t, "gs-b", "boss@gs.test")
		keys := []string{"gs-1", "gs-2", "gs-3"}
		ids := map[*orgScene]map[string]string{p: {}, q: {}}
		for _, scene := range []*orgScene{p, q} {
			for _, key := range keys {
				ids[scene][key] = createProject(t, s.url, scene.admin.cookie, key).ID
			}
		}
		exercise := func(victim, bystander *orgScene) {
			for _, scene := range []*orgScene{victim, bystander} {
				s.dupSpace(t, scene, "gs-space", ids[scene]["gs-1"], ids[scene]["gs-2"])
			}
			before := s.snapshot(t, bystander.admin, "/gavelspaces/gs-space", "/gavelspaces")
			require.Contains(t, before, `"gs-1"`)
			require.Contains(t, before, `"created_at"`)
			unchanged := func(step string) {
				assert.Equal(t, before, s.snapshot(t, bystander.admin, "/gavelspaces/gs-space", "/gavelspaces"), step)
			}

			victim.admin.expect(t, http.StatusOK, apiRequest{http.MethodPost, "/gavelspaces/gs-space/declaration", `{"project_keys":["gs-3"]}`})
			unchanged("declare")
			victim.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodDelete, "/gavelspaces/gs-space/projects/" + ids[victim]["gs-1"], ""})
			unchanged("take a project out")
			victim.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/gavelspaces/gs-space/projects", fmt.Sprintf(`{"project_id":%q}`, ids[victim]["gs-1"])})
			unchanged("add a project")
			victim.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodDelete, "/gavelspaces/gs-space", ""})
			victim.admin.expect(t, http.StatusNotFound, get("/gavelspaces/gs-space"))
			unchanged("delete")

			bystander.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/gavelspaces/gs-space/projects", fmt.Sprintf(`{"project_id":%q}`, ids[bystander]["gs-3"])})
			var detail struct {
				Projects []struct {
					Key string `json:"key"`
				} `json:"projects"`
			}
			require.NoError(t, json.Unmarshal(bystander.admin.expect(t, http.StatusOK, get("/gavelspaces/gs-space")), &detail))
			var found []string
			for _, project := range detail.Projects {
				found = append(found, project.Key)
			}
			assert.ElementsMatch(t, keys, found)
		}
		exercise(q, p)
		exercise(p, q)
	})

	t.Run("organizations-07 the same key, commit and branch in two organizations", func(t *testing.T) {
		p := s.bare(t, "key-a", "boss@key.test")
		q := s.bare(t, "key-b", "boss@key.test")
		exercise := func(victim, bystander *orgScene, key string) {
			ids := map[*orgScene]string{}
			for _, scene := range []*orgScene{bystander, victim} {
				project := s.dupProject(t, scene, key, "key-commit-1", "key-fp-a")
				ids[scene] = project.ID
				s.dupPleading(t, scene, key, http.StatusCreated, "key-title", "key-commit-1")
				s.dupSpace(t, scene, "key-space-"+key, project.ID)
			}
			watched := []string{
				"/projects/" + key, "/projects/" + key + "/casefiles", "/projects/" + key + "/baseline",
				"/projects/" + key + "/pleadings", "/pleadings", "/gavelspaces/key-space-" + key,
			}
			before := s.snapshot(t, bystander.admin, watched...)
			require.Contains(t, before, "key-fp-a")

			ingest := sender{api: s.api, token: victim.adminToken}
			second, err := ingest.run(ids[victim], "key-commit-2", "", findingsEvidence("key-fp-a", "key-fp-b"))
			require.NoError(t, err)
			victim.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/" + key + "/quality-gate", `{"rules":[]}`})
			victim.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/" + key + "/default-branch", `{"default_branch":"dev"}`})
			victim.admin.expect(t, http.StatusNoContent, apiRequest{http.MethodPut, "/projects/" + key + "/languages", `{"languages":["go"]}`})
			s.dupPleading(t, victim, key, http.StatusOK, "key-title-changed", "key-commit-2")
			assert.Equal(t, before, s.snapshot(t, bystander.admin, watched...))

			var own struct {
				New      int `json:"new_findings"`
				Existing int `json:"existing_findings"`
			}
			require.NoError(t, json.Unmarshal(victim.admin.expect(t, http.StatusOK, get("/casefiles/"+second)), &own))
			assert.Equal(t, 1, own.New)

			next, err := sender{api: s.api, token: bystander.adminToken}.run(ids[bystander], "key-commit-2", "", findingsEvidence("key-fp-a", "key-fp-b"))
			require.NoError(t, err)
			var later struct {
				New      int `json:"new_findings"`
				Existing int `json:"existing_findings"`
			}
			require.NoError(t, json.Unmarshal(bystander.admin.expect(t, http.StatusOK, get("/casefiles/"+next)), &later))
			assert.Equal(t, 1, later.New, "what the other organization accepted is not accepted here")
			assert.Equal(t, 1, later.Existing)
		}
		exercise(q, p, "key-one")
		exercise(p, q, "key-two")
	})
}
