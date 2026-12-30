//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/server/internal/servertest"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

const (
	temporaryPassword = "tokens-temporary-pass-1!"
	tenantSlug        = "default"
)

type lockedBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.String()
}

type tokensServer struct {
	api     string
	url     string
	dsn     string
	db      *database.DB
	log     *lockedBuffer
	admin   *http.Cookie
	project projectOnServer
	runID   string
	pleadID string
	space   string
	people  atomic.Int64
}

type caller struct {
	server *tokensServer
	cookie *http.Cookie
	bearer string
}

type apiRequest struct {
	method string
	path   string
	body   string
}

type mintedToken struct {
	ID     string `json:"id"`
	Token  string `json:"token"`
	Prefix string `json:"prefix"`
}

type person struct {
	ID      string
	Email   string
	Session *http.Cookie
}

type listedToken struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Prefix    string    `json:"prefix"`
	Scopes    []string  `json:"scopes"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt *string   `json:"expires_at"`
	IsRevoked bool      `json:"is_revoked"`
	IsExpired bool      `json:"is_expired"`
}

func startTokensServer(t *testing.T) *tokensServer {
	t.Helper()
	dsn := testkit.TestDSN(t)
	db := servertest.SeededDB(t)
	port := freePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	logs := &lockedBuffer{}

	cmd := exec.Command(serverBinary(t), "serve")
	cmd.Env = []string{
		"GAVEL_DATABASE_URL=" + dsn,
		"GAVEL_ADDR=" + addr,
		"GAVEL_SECURE_COOKIES=false",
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

	return &tokensServer{api: url + "/api/v1", url: url, dsn: dsn, db: db, log: logs}
}

func (s *tokensServer) asSession(cookie *http.Cookie) caller {
	return caller{server: s, cookie: cookie}
}

func (s *tokensServer) asToken(token string) caller {
	return caller{server: s, bearer: token}
}

func (c caller) send(t *testing.T, r apiRequest) (int, []byte) {
	t.Helper()
	return sendJSON(t, r.method, c.server.api+r.path, r.body, c.cookie, c.bearer)
}

func (c caller) status(t *testing.T, r apiRequest) int {
	t.Helper()
	status, _ := c.send(t, r)
	return status
}

func (c caller) expect(t *testing.T, want int, r apiRequest) []byte {
	t.Helper()
	status, body := c.send(t, r)
	require.Equal(t, want, status, "%s %s: %s", r.method, r.path, body)
	return body
}

func get(path string) apiRequest { return apiRequest{method: http.MethodGet, path: path} }

func (s *tokensServer) mint(t *testing.T, c caller, scopes []string, days int) mintedToken {
	t.Helper()
	request := map[string]any{"name": "tokens-e2e", "scopes": scopes}
	if days != 0 {
		request["expires_in_days"] = days
	}
	encoded, err := json.Marshal(request)
	require.NoError(t, err)
	body := c.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/me/tokens", string(encoded)})
	var minted mintedToken
	require.NoError(t, json.Unmarshal(body, &minted))
	require.NotEmpty(t, minted.Token)
	return minted
}

func (s *tokensServer) mintStatus(t *testing.T, c caller, scopes string, days string) int {
	t.Helper()
	extra := ""
	if days != "" {
		extra = `,"expires_in_days":` + days
	}
	status, _ := c.send(t, apiRequest{http.MethodPost, "/me/tokens", fmt.Sprintf(`{"name":"tokens-e2e","scopes":%s%s}`, scopes, extra)})
	return status
}

func (s *tokensServer) newPerson(t *testing.T, role string) person {
	t.Helper()
	n := s.people.Add(1)
	email := fmt.Sprintf("%s-%d@tokens.example", role, n)
	body := s.asSession(s.admin).expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/admin/users",
		fmt.Sprintf(`{"email":%q,"display_name":"Tokens %d","password":%q,"role":%q}`, email, n, temporaryPassword, role)})
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &created))
	return person{ID: created.ID, Email: email, Session: settledSession(t, s.url, email, temporaryPassword)}
}

func (s *tokensServer) listTokens(t *testing.T, c caller) []listedToken {
	t.Helper()
	body := c.expect(t, http.StatusOK, get("/me/tokens"))
	var listed struct {
		Items []listedToken `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &listed))
	return listed.Items
}

func (s *tokensServer) works(t *testing.T, token string) int {
	t.Helper()
	return s.asToken(token).status(t, get("/me"))
}

func (s *tokensServer) setStoredDates(t *testing.T, tokenID, assignment string) {
	t.Helper()
	result, err := s.db.ExecContext(context.Background(), "UPDATE iam_api_tokens SET "+assignment+" WHERE id = $1", tokenID)
	require.NoError(t, err)
	affected, err := result.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, affected)
}

func (s *tokensServer) loginStatus(t *testing.T, email, password string) int {
	t.Helper()
	status, _ := sendJSON(t, http.MethodPost, s.api+"/sessions", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), nil, "")
	return status
}

func (s *tokensServer) revokedCount(t *testing.T, c caller, userID string) int {
	t.Helper()
	body := c.expect(t, http.StatusOK, apiRequest{method: http.MethodDelete, path: "/admin/users/" + userID + "/tokens"})
	var answer struct {
		Revoked int `json:"revoked"`
	}
	require.NoError(t, json.Unmarshal(body, &answer))
	return answer.Revoked
}

func (s *tokensServer) snapshot(t *testing.T, c caller, paths ...string) string {
	t.Helper()
	var all strings.Builder
	for _, path := range paths {
		all.Write(c.expect(t, http.StatusOK, get(path)))
		all.WriteString("\n")
	}
	return all.String()
}

func (s *tokensServer) refusedWith(t *testing.T, token string, requests []apiRequest) {
	t.Helper()
	for _, r := range requests {
		status, body := s.asToken(token).send(t, r)
		assert.Equal(t, http.StatusForbidden, status, "%s %s: %s", r.method, r.path, body)
	}
}

func (s *tokensServer) seedScene(t *testing.T) {
	t.Helper()
	s.admin = adminSession(t, s.url)
	administrator := s.asSession(s.admin)
	s.project = createProject(t, s.url, s.admin, "tokens-shared")
	ingest := sender{api: s.api, token: s.mint(t, administrator, []string{"ingest"}, 0).Token}

	runID, err := ingest.open(s.project.ID, "tokens-commit-1", "")
	require.NoError(t, err)
	administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/casefiles/" + runID + "/source", `{"files":[{"path":"a.go","content":"package a"}]}`})
	require.NoError(t, ingest.send(runID, findingsEvidence("tokens-a")))
	s.runID = runID

	body := administrator.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/projects/tokens-shared/pleadings",
		`{"number":1,"title":"t","petitioner":"p","source_branch":"feature","target_branch":"main","commit_sha":"tokens-commit-1","run_branch":"main"}`})
	var filed struct {
		ID string `json:"pleading_id"`
	}
	require.NoError(t, json.Unmarshal(body, &filed))
	s.pleadID = filed.ID

	s.space = "tokens-space"
	administrator.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/gavelspaces", `{"name":"tokens-space"}`})
	administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/gavelspaces/tokens-space/projects", fmt.Sprintf(`{"project_id":%q}`, s.project.ID)})
}

func TestServer_TokensPromises(t *testing.T) {
	s := startTokensServer(t)
	s.seedScene(t)
	administrator := s.asSession(s.admin)
	projectKey := "tokens-shared"

	t.Run("tokens-01", func(t *testing.T) {
		session := s.asSession(s.newPerson(t, "maintainer").Session)
		doomed := s.mint(t, session, []string{"read"}, 0)
		bystander := s.mint(t, session, []string{"read"}, 0)
		require.Equal(t, http.StatusOK, s.works(t, doomed.Token))

		session.expect(t, http.StatusNoContent, apiRequest{method: http.MethodDelete, path: "/me/tokens/" + doomed.ID})

		assert.Equal(t, http.StatusUnauthorized, s.works(t, doomed.Token))
		assert.Equal(t, http.StatusOK, s.works(t, bystander.Token))
	})

	t.Run("tokens-02", func(t *testing.T) {
		session := s.asSession(s.newPerson(t, "maintainer").Session)
		minted := s.mint(t, session, []string{"read"}, 1)
		var listed listedToken
		for _, item := range s.listTokens(t, session) {
			if item.ID == minted.ID {
				listed = item
			}
		}
		require.NotNil(t, listed.ExpiresAt, "a token of 1 day has an end")
		end, err := time.Parse(time.RFC3339Nano, *listed.ExpiresAt)
		require.NoError(t, err)
		assert.InDelta(t, float64(24*time.Hour), float64(end.Sub(listed.CreatedAt)), float64(time.Minute))
		bearer := s.asToken(minted.Token)
		require.Equal(t, http.StatusOK, bearer.status(t, get("/me")))
		require.Equal(t, http.StatusOK, bearer.status(t, get("/projects")))

		s.setStoredDates(t, minted.ID, "created_at = now() - interval '2 days', expires_at = now() - interval '1 day'")

		assert.Equal(t, http.StatusUnauthorized, bearer.status(t, get("/me")))
		assert.Equal(t, http.StatusUnauthorized, bearer.status(t, get("/projects")))
	})

	t.Run("tokens-03", func(t *testing.T) {
		reads := []apiRequest{
			get("/projects"),
			get("/projects/" + projectKey + "/casefiles"),
			get("/projects/" + projectKey + "/pleadings"),
			get("/casefiles?project_id=" + s.project.ID),
			get("/casefiles/" + s.runID),
			get("/casefiles/" + s.runID + "/source?path=a.go"),
			get("/findings"),
			get("/findings/history?gavelspace=" + s.space),
			get("/search?q=a"),
			get("/pleadings"),
			get("/pleadings/" + s.pleadID),
			get("/gavelspaces"),
			get("/gavelspaces/" + s.space),
			get("/me/tokens"),
		}
		reader := s.mint(t, administrator, []string{"read", "admin"}, 0).Token
		for _, r := range reads {
			assert.Equal(t, http.StatusOK, s.asToken(reader).status(t, r), "a token that reads must read %s", r.path)
		}
		for _, scopes := range [][]string{{"project_sync"}, {"ingest"}} {
			narrow := s.mint(t, administrator, scopes, 0).Token
			s.refusedWith(t, narrow, reads)
		}
	})

	t.Run("tokens-04", func(t *testing.T) {
		ingest := s.mint(t, administrator, []string{"ingest"}, 0).Token
		sending := sender{api: s.api, token: ingest}
		openRun, err := sending.open(s.project.ID, "tokens-commit-04", "")
		require.NoError(t, err)
		writes := []apiRequest{
			{http.MethodPost, "/casefiles", fmt.Sprintf(`{"project_id":%q,"commit_sha":"tokens-commit-04b","branch":"main"}`, s.project.ID)},
			{http.MethodPost, "/casefiles/" + openRun + "/evidence", findingsEvidence("tokens-04")},
			{http.MethodPost, "/casefiles/" + openRun + "/finalize", `{"tests":"passed"}`},
			{http.MethodPost, "/casefiles/" + openRun + "/source", `{"files":[{"path":"b.go","content":"package b"}]}`},
			{http.MethodPost, "/projects/" + projectKey + "/pleadings", `{"number":4,"title":"t","petitioner":"p","source_branch":"f4","target_branch":"main","commit_sha":"tokens-commit-1","run_branch":"main"}`},
		}
		reader := s.mint(t, administrator, []string{"read"}, 0).Token
		paths := []string{"/casefiles?project_id=" + s.project.ID, "/casefiles/" + openRun, "/pleadings"}
		before := s.snapshot(t, s.asToken(reader), paths...)
		for _, scopes := range [][]string{{"read"}, {"project_sync"}, {"admin"}} {
			s.refusedWith(t, s.mint(t, administrator, scopes, 0).Token, writes)
		}
		assert.Equal(t, before, s.snapshot(t, s.asToken(reader), paths...), "nothing was stored")

		bearer := s.asToken(ingest)
		bearer.expect(t, http.StatusCreated, writes[0])
		bearer.expect(t, http.StatusCreated, writes[1])
		bearer.expect(t, http.StatusNoContent, writes[3])
		bearer.expect(t, http.StatusOK, writes[2])
		bearer.expect(t, http.StatusCreated, writes[4])
	})

	t.Run("tokens-05", func(t *testing.T) {
		target := s.newPerson(t, "maintainer")
		targetToken := s.mint(t, s.asSession(target.Session), []string{"read"}, 0)
		requests := []apiRequest{
			get("/admin/users"),
			{http.MethodPost, "/admin/users", `{"email":"created-by-token@tokens.example","display_name":"X","password":"tokens-created-pass-1!","role":"viewer"}`},
			{http.MethodPatch, "/admin/users/" + target.ID, `{"role":"viewer"}`},
			{http.MethodPost, "/admin/users/" + target.ID + "/password", `{"password":"tokens-replaced-pass-1!"}`},
			get("/admin/users/" + target.ID + "/tokens"),
			{method: http.MethodDelete, path: "/admin/users/" + target.ID + "/tokens"},
		}
		watch := []string{"/admin/users", "/admin/users/" + target.ID + "/tokens"}
		before := s.snapshot(t, administrator, watch...)

		s.refusedWith(t, s.mint(t, administrator, []string{"read", "ingest", "project_sync"}, 0).Token, requests)

		assert.Equal(t, before, s.snapshot(t, administrator, watch...))
		assert.Equal(t, http.StatusOK, s.works(t, targetToken.Token), "the token of the person was not revoked")
		assert.Equal(t, http.StatusOK, s.loginStatus(t, target.Email, newPassword), "the password of the person is the same")

		admin := s.asToken(s.mint(t, administrator, []string{"admin"}, 0).Token)
		admin.expect(t, http.StatusOK, requests[0])
		admin.expect(t, http.StatusCreated, requests[1])
		admin.expect(t, http.StatusOK, requests[2])
		admin.expect(t, http.StatusNoContent, requests[3])
		admin.expect(t, http.StatusOK, requests[4])
		admin.expect(t, http.StatusOK, requests[5])
	})

	t.Run("tokens-06", func(t *testing.T) {
		createProject(t, s.url, s.admin, "tokens-gated")
		requests := []apiRequest{
			{http.MethodPut, "/projects/tokens-gated/quality-gate", `{"rules":[{"subtype":"code_quality","strategy":{"type":"zero_tolerance"}}]}`},
			{http.MethodPut, "/projects/tokens-gated/default-branch", `{"default_branch":"trunk"}`},
			{http.MethodPut, "/projects/tokens-gated/languages", `{"languages":["go"]}`},
		}
		reader := s.asToken(s.mint(t, administrator, []string{"read"}, 0).Token)
		before := s.snapshot(t, reader, "/projects/tokens-gated")

		s.refusedWith(t, s.mint(t, administrator, []string{"ingest", "project_sync"}, 0).Token, requests)

		assert.Equal(t, before, s.snapshot(t, reader, "/projects/tokens-gated"))
		admin := s.asToken(s.mint(t, administrator, []string{"admin"}, 0).Token)
		for _, r := range requests {
			admin.expect(t, http.StatusNoContent, r)
		}
		assert.NotEqual(t, before, s.snapshot(t, reader, "/projects/tokens-gated"), "the same requests change the project when the token has admin")
	})

	t.Run("tokens-07", func(t *testing.T) {
		held := createProject(t, s.url, s.admin, "tokens-held")
		other := createProject(t, s.url, s.admin, "tokens-other")
		administrator.expect(t, http.StatusCreated, apiRequest{http.MethodPost, "/gavelspaces", `{"name":"tokens-doomed"}`})
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/gavelspaces/tokens-doomed/projects", fmt.Sprintf(`{"project_id":%q}`, held.ID)})
		requests := []apiRequest{
			{http.MethodPost, "/gavelspaces", `{"name":"tokens-born"}`},
			{http.MethodPost, "/gavelspaces/tokens-doomed/projects", fmt.Sprintf(`{"project_id":%q}`, other.ID)},
			{method: http.MethodDelete, path: "/gavelspaces/tokens-doomed/projects/" + held.ID},
			{method: http.MethodDelete, path: "/gavelspaces/tokens-doomed"},
		}
		reader := s.asToken(s.mint(t, administrator, []string{"read"}, 0).Token)
		watch := []string{"/gavelspaces", "/gavelspaces/tokens-doomed"}
		before := s.snapshot(t, reader, watch...)

		s.refusedWith(t, s.mint(t, administrator, []string{"ingest", "project_sync"}, 0).Token, requests)

		assert.Equal(t, before, s.snapshot(t, reader, watch...))
		admin := s.asToken(s.mint(t, administrator, []string{"admin"}, 0).Token)
		admin.expect(t, http.StatusCreated, requests[0])
		admin.expect(t, http.StatusNoContent, requests[1])
		admin.expect(t, http.StatusNoContent, requests[2])
		admin.expect(t, http.StatusNoContent, requests[3])
	})

	t.Run("tokens-08", func(t *testing.T) {
		createProject(t, s.url, s.admin, "tokens-ungated")
		requests := []apiRequest{
			{http.MethodPost, "/projects", `{"key":"tokens-created","name":"Created","target_pattern":"//..."}`},
			{http.MethodPost, "/projects/tokens-ungated/quality-gate", `{"rules":[{"subtype":"code_quality","strategy":{"type":"zero_tolerance"}}]}`},
			{http.MethodPost, "/gavelspaces/tokens-declared/declaration", `{"project_keys":["tokens-ungated"]}`},
		}
		reader := s.asToken(s.mint(t, administrator, []string{"read"}, 0).Token)
		watch := []string{"/projects", "/projects/tokens-ungated", "/gavelspaces"}
		before := s.snapshot(t, reader, watch...)

		for _, scopes := range [][]string{{"read"}, {"ingest"}} {
			s.refusedWith(t, s.mint(t, administrator, scopes, 0).Token, requests)
		}

		assert.Equal(t, before, s.snapshot(t, reader, watch...), "nothing was created")
		sync := s.asToken(s.mint(t, administrator, []string{"project_sync"}, 0).Token)
		sync.expect(t, http.StatusCreated, requests[0])
		sync.expect(t, http.StatusCreated, requests[1])
		sync.expect(t, http.StatusOK, requests[2])
		assert.NotEqual(t, before, s.snapshot(t, reader, watch...))
	})

	t.Run("tokens-09", func(t *testing.T) {
		weak := s.asToken(s.mint(t, administrator, []string{"read", "ingest", "project_sync"}, 0).Token)
		before := len(s.listTokens(t, administrator))

		assert.Equal(t, http.StatusForbidden, weak.status(t, apiRequest{http.MethodPost, "/me/tokens", `{"name":"x","scopes":["read"]}`}))

		assert.Equal(t, before, len(s.listTokens(t, administrator)))
		strong := s.mint(t, administrator, []string{"admin"}, 0).Token
		s.mint(t, s.asToken(strong), []string{"admin"}, 0)
		assert.Equal(t, before+2, len(s.listTokens(t, administrator)))
	})

	t.Run("tokens-10", func(t *testing.T) {
		weak := s.asToken(s.mint(t, administrator, []string{"read", "ingest", "project_sync"}, 0).Token)
		victim := s.mint(t, administrator, []string{"read"}, 0)

		assert.Equal(t, http.StatusForbidden, weak.status(t, apiRequest{method: http.MethodDelete, path: "/me/tokens/" + victim.ID}))
		assert.Equal(t, http.StatusOK, s.works(t, victim.Token))

		strong := s.asToken(s.mint(t, administrator, []string{"admin"}, 0).Token)
		strong.expect(t, http.StatusNoContent, apiRequest{method: http.MethodDelete, path: "/me/tokens/" + victim.ID})
		assert.Equal(t, http.StatusUnauthorized, s.works(t, victim.Token))
	})

	t.Run("tokens-11", func(t *testing.T) {
		owner := s.newPerson(t, "admin")
		session := s.asSession(owner.Session)
		weak := s.asToken(s.mint(t, session, []string{"read", "ingest", "project_sync"}, 0).Token)
		change := apiRequest{http.MethodPost, "/me/password", fmt.Sprintf(`{"current_password":%q,"new_password":"tokens-changed-pass-1!"}`, newPassword)}

		assert.Equal(t, http.StatusForbidden, weak.status(t, change))

		assert.Equal(t, http.StatusOK, s.loginStatus(t, owner.Email, newPassword))
		assert.Equal(t, http.StatusUnauthorized, s.loginStatus(t, owner.Email, "tokens-changed-pass-1!"))
		strong := s.asToken(s.mint(t, session, []string{"admin"}, 0).Token)
		strong.expect(t, http.StatusNoContent, change)
		assert.Equal(t, http.StatusOK, s.loginStatus(t, owner.Email, "tokens-changed-pass-1!"))
	})

	t.Run("tokens-12", func(t *testing.T) {
		adminOnly := s.asToken(s.mint(t, administrator, []string{"admin"}, 0).Token)
		before := len(s.listTokens(t, administrator))

		assert.Equal(t, http.StatusForbidden, adminOnly.status(t, apiRequest{http.MethodPost, "/me/tokens", `{"name":"x","scopes":["ingest"]}`}))
		assert.Equal(t, http.StatusForbidden, adminOnly.status(t, apiRequest{http.MethodPost, "/me/tokens", `{"name":"x","scopes":["project_sync"]}`}))

		assert.Equal(t, before, len(s.listTokens(t, administrator)))
		assert.Equal(t, http.StatusCreated, adminOnly.status(t, apiRequest{http.MethodPost, "/me/tokens", `{"name":"x","scopes":["admin"]}`}))
	})

	t.Run("tokens-13", func(t *testing.T) {
		weekLong := s.asToken(s.mint(t, administrator, []string{"admin"}, 7).Token)
		before := len(s.listTokens(t, administrator))

		assert.Equal(t, http.StatusForbidden, s.mintStatus(t, weekLong, `["admin"]`, "30"))
		assert.Equal(t, http.StatusForbidden, s.mintStatus(t, weekLong, `["admin"]`, "8"))
		assert.Equal(t, http.StatusForbidden, s.mintStatus(t, weekLong, `["admin"]`, ""))

		assert.Equal(t, before, len(s.listTokens(t, administrator)))
		assert.Equal(t, http.StatusCreated, s.mintStatus(t, weekLong, `["admin"]`, "3"))
		assert.Equal(t, before+1, len(s.listTokens(t, administrator)))
	})

	t.Run("tokens-14", func(t *testing.T) {
		session := s.asSession(s.newPerson(t, "viewer").Session)

		for _, scopes := range []string{`["ingest"]`, `["project_sync"]`, `["admin"]`, `["read","ingest"]`} {
			assert.Equal(t, http.StatusForbidden, s.mintStatus(t, session, scopes, ""), scopes)
		}

		assert.Empty(t, s.listTokens(t, session))
		assert.Equal(t, http.StatusCreated, s.mintStatus(t, session, `["read"]`, ""))
		assert.Len(t, s.listTokens(t, session), 1)
	})

	t.Run("tokens-15", func(t *testing.T) {
		session := s.asSession(s.newPerson(t, "maintainer").Session)

		assert.Equal(t, http.StatusForbidden, s.mintStatus(t, session, `["admin"]`, ""))
		assert.Equal(t, http.StatusForbidden, s.mintStatus(t, session, `["project_sync"]`, ""))

		assert.Empty(t, s.listTokens(t, session))
		assert.Equal(t, http.StatusCreated, s.mintStatus(t, session, `["ingest","read"]`, ""))
		assert.Len(t, s.listTokens(t, session), 1)
	})

	t.Run("tokens-16 and tokens-27", func(t *testing.T) {
		owner := s.newPerson(t, "admin")
		session := s.asSession(owner.Session)
		strong := s.asToken(s.mint(t, session, []string{"admin", "ingest"}, 0).Token)
		syncOnly := s.mint(t, session, []string{"project_sync"}, 0).Token
		open := apiRequest{http.MethodPost, "/casefiles", fmt.Sprintf(`{"project_id":%q,"commit_sha":"tokens-commit-16","branch":"main"}`, s.project.ID)}
		listUsers := get("/admin/users")
		require.Equal(t, http.StatusCreated, strong.status(t, open))
		require.Equal(t, http.StatusOK, strong.status(t, listUsers))
		var before struct {
			Permissions []string `json:"permissions"`
		}
		require.NoError(t, json.Unmarshal(s.asToken(syncOnly).expect(t, http.StatusOK, get("/me")), &before))
		require.Equal(t, []string{"sync_projects"}, before.Permissions)

		administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + owner.ID, `{"role":"viewer"}`})

		assert.Equal(t, http.StatusForbidden, strong.status(t, open))
		assert.Equal(t, http.StatusForbidden, strong.status(t, listUsers))
		var after struct {
			Permissions []string `json:"permissions"`
		}
		require.NoError(t, json.Unmarshal(s.asToken(syncOnly).expect(t, http.StatusOK, get("/me")), &after))
		assert.NotContains(t, after.Permissions, "sync_projects")
	})

	t.Run("tokens-17", func(t *testing.T) {
		owner := s.newPerson(t, "maintainer")
		token := s.mint(t, s.asSession(owner.Session), []string{"read"}, 0).Token
		require.Equal(t, http.StatusOK, s.works(t, token))

		administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + owner.ID, `{"is_active":false}`})

		assert.Equal(t, http.StatusUnauthorized, s.works(t, token))
	})

	t.Run("tokens-18", func(t *testing.T) {
		owner := s.newPerson(t, "maintainer")
		token := s.asToken(s.mint(t, s.asSession(owner.Session), []string{"read", "ingest"}, 0).Token)
		open := apiRequest{http.MethodPost, "/casefiles", fmt.Sprintf(`{"project_id":%q,"commit_sha":"tokens-commit-18","branch":"main"}`, s.project.ID)}
		require.Equal(t, http.StatusOK, token.status(t, get("/projects")))

		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/admin/users/" + owner.ID + "/password", fmt.Sprintf(`{"password":%q}`, temporaryPassword)})

		assert.Equal(t, http.StatusForbidden, token.status(t, get("/projects")))
		assert.Equal(t, http.StatusForbidden, token.status(t, open))
		settledSession(t, s.url, owner.Email, temporaryPassword)
		assert.Equal(t, http.StatusOK, token.status(t, get("/projects")))
		assert.Equal(t, http.StatusCreated, token.status(t, open))
	})

	t.Run("tokens-19", func(t *testing.T) {
		owner := s.newPerson(t, "maintainer")
		stranger := s.newPerson(t, "maintainer")
		minted := s.mint(t, s.asSession(owner.Session), []string{"read"}, 0)
		strangerSession := s.asSession(stranger.Session)
		require.Contains(t, s.listTokenIDs(t, s.asSession(owner.Session)), minted.ID)

		strangerSession.expect(t, http.StatusNotFound, apiRequest{method: http.MethodDelete, path: "/me/tokens/" + minted.ID})

		assert.Equal(t, http.StatusOK, s.works(t, minted.Token))
		assert.NotContains(t, s.listTokenIDs(t, strangerSession), minted.ID)
	})

	t.Run("tokens-20", func(t *testing.T) {
		owner := s.newPerson(t, "maintainer")
		session := s.asSession(owner.Session)
		minted := s.mint(t, session, []string{"read"}, 0)
		assert.Equal(t, minted.Token[:12], minted.Prefix)
		own := session.expect(t, http.StatusOK, get("/me/tokens"))
		seenByAdministrator := administrator.expect(t, http.StatusOK, get("/admin/users/"+owner.ID+"/tokens"))

		for _, body := range [][]byte{own, seenByAdministrator} {
			var listed struct {
				Items []map[string]any `json:"items"`
			}
			require.NoError(t, json.Unmarshal(body, &listed))
			require.Len(t, listed.Items, 1)
			assert.Equal(t, minted.Token[:12], listed.Items[0]["prefix"])
			assert.NotContains(t, string(body), minted.Token[12:])
			assert.NotContains(t, listed.Items[0], "token")
		}
	})

	t.Run("tokens-21", func(t *testing.T) {
		owner := s.newPerson(t, "maintainer")
		minted := s.mint(t, s.asSession(owner.Session), []string{"read"}, 0)
		require.Equal(t, http.StatusOK, s.works(t, minted.Token))
		digest := sha256.Sum256([]byte(minted.Token))

		assert.Positive(t, s.rowsMentioning(t, hex.EncodeToString(digest[:])), "the search sees what the database stores of the token")
		assert.Zero(t, s.rowsMentioning(t, minted.Token))
		assert.Zero(t, s.rowsMentioning(t, minted.Token[12:]))
		logged := s.log.String()
		assert.NotEmpty(t, logged)
		assert.NotContains(t, logged, minted.Token[12:])
	})

	t.Run("tokens-22", func(t *testing.T) {
		waiting := s.newPerson(t, "maintainer")
		session := s.asSession(waiting.Session)
		first := s.mint(t, session, []string{"read"}, 0)
		second := s.mint(t, session, []string{"read", "ingest"}, 0)
		require.Equal(t, http.StatusOK, s.works(t, first.Token))
		require.Equal(t, http.StatusOK, s.works(t, second.Token))
		administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + waiting.ID, `{"is_active":false}`})

		assert.Equal(t, 2, s.revokedCount(t, administrator, waiting.ID))

		administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + waiting.ID, `{"is_active":true}`})
		assert.Equal(t, http.StatusUnauthorized, s.works(t, first.Token))
		assert.Equal(t, http.StatusUnauthorized, s.works(t, second.Token))

		temporary := s.newPerson(t, "maintainer")
		held := s.mint(t, s.asSession(temporary.Session), []string{"read"}, 0)
		administrator.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/admin/users/" + temporary.ID + "/password", fmt.Sprintf(`{"password":%q}`, temporaryPassword)})
		assert.Equal(t, 1, s.revokedCount(t, administrator, temporary.ID))
		settledSession(t, s.url, temporary.Email, temporaryPassword)
		assert.Equal(t, http.StatusUnauthorized, s.works(t, held.Token))
	})

	t.Run("tokens-23", func(t *testing.T) {
		ingest := s.asToken(s.mint(t, administrator, []string{"ingest"}, 0).Token)

		ingest.expect(t, http.StatusOK, get("/projects/"+projectKey))
		ingest.expect(t, http.StatusOK, get("/projects/"+projectKey+"/baseline"))

		assert.Equal(t, http.StatusForbidden, ingest.status(t, get("/projects")))
		assert.Equal(t, http.StatusForbidden, ingest.status(t, get("/casefiles?project_id="+s.project.ID)))
	})

	t.Run("tokens-24", func(t *testing.T) {
		session := s.asSession(s.newPerson(t, "maintainer").Session)

		for _, days := range []string{"0", "-1", "366"} {
			assert.Equal(t, http.StatusBadRequest, s.mintStatus(t, session, `["read"]`, days), days)
		}

		assert.Empty(t, s.listTokens(t, session))
		assert.Equal(t, http.StatusCreated, s.mintStatus(t, session, `["read"]`, "1"))
		assert.Equal(t, http.StatusCreated, s.mintStatus(t, session, `["read"]`, "365"))
		assert.Len(t, s.listTokens(t, session), 2)
	})

	t.Run("tokens-25", func(t *testing.T) {
		session := s.asSession(s.newPerson(t, "maintainer").Session)
		minted := s.mint(t, session, []string{"read"}, 0)
		listed := s.listTokens(t, session)
		require.Len(t, listed, 1)
		assert.Nil(t, listed[0].ExpiresAt)
		assert.False(t, listed[0].IsExpired)

		s.setStoredDates(t, minted.ID, "created_at = now() - interval '400 days'")

		assert.Equal(t, http.StatusOK, s.works(t, minted.Token))
	})

	t.Run("tokens-26", func(t *testing.T) {
		owner := s.newPerson(t, "maintainer")
		minted := s.mint(t, s.asSession(owner.Session), []string{"read"}, 0)
		signOut := apiRequest{method: http.MethodDelete, path: "/sessions/current"}

		assert.Equal(t, http.StatusForbidden, s.asToken(minted.Token).status(t, signOut))

		assert.Equal(t, http.StatusOK, s.works(t, minted.Token))
		s.asSession(owner.Session).expect(t, http.StatusNoContent, signOut)
	})

	t.Run("tokens-28", func(t *testing.T) {
		owner := s.newPerson(t, "maintainer")
		session := s.asSession(owner.Session)
		minted := s.mint(t, session, []string{"read"}, 0)
		require.Equal(t, http.StatusOK, s.asToken(minted.Token).status(t, get("/projects")))

		session.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/me/password", fmt.Sprintf(`{"current_password":%q,"new_password":"tokens-changed-pass-2!"}`, newPassword)})

		assert.Equal(t, http.StatusUnauthorized, s.loginStatus(t, owner.Email, newPassword))
		assert.Equal(t, http.StatusOK, s.loginStatus(t, owner.Email, "tokens-changed-pass-2!"))
		assert.Equal(t, http.StatusOK, s.asToken(minted.Token).status(t, get("/projects")))
	})

	t.Run("tokens-29", func(t *testing.T) {
		revoked := s.newPerson(t, "maintainer")
		kept := s.newPerson(t, "maintainer")
		revokedTokens := []mintedToken{
			s.mint(t, s.asSession(revoked.Session), []string{"read"}, 0),
			s.mint(t, s.asSession(revoked.Session), []string{"read", "ingest"}, 0),
		}
		keptToken := s.mint(t, s.asSession(kept.Session), []string{"read"}, 0)
		expired := s.mint(t, s.asSession(revoked.Session), []string{"read"}, 1)
		s.setStoredDates(t, expired.ID, "created_at = now() - interval '2 days', expires_at = now() - interval '1 day'")
		for _, token := range append(revokedTokens, keptToken) {
			require.Equal(t, http.StatusOK, s.works(t, token.Token))
		}
		for _, id := range []string{revoked.ID, kept.ID} {
			administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + id, `{"is_active":false}`})
		}

		said := s.setPassword(t, revoked.Email, "--revoke-tokens")
		s.setPassword(t, kept.Email)

		assert.Contains(t, said, "revoked 2 tokens")
		for _, id := range []string{revoked.ID, kept.ID} {
			administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + id, `{"is_active":true}`})
		}
		for _, token := range revokedTokens {
			assert.Equal(t, http.StatusUnauthorized, s.works(t, token.Token))
		}
		assert.Equal(t, http.StatusForbidden, s.asToken(keptToken.Token).status(t, get("/projects")), "without the flag the token only waits for the new password")
		settledSession(t, s.url, kept.Email, temporaryPassword)
		assert.Equal(t, http.StatusOK, s.works(t, keptToken.Token))
	})

	t.Run("tokens-30", func(t *testing.T) {
		ingest := s.asToken(s.mint(t, administrator, []string{"ingest"}, 0).Token)

		status, body := ingest.send(t, get("/projects"))

		require.Equal(t, http.StatusForbidden, status)
		var problem struct {
			Detail            string `json:"detail"`
			MissingPermission bool   `json:"missing_permission"`
		}
		require.NoError(t, json.Unmarshal(body, &problem))
		assert.True(t, problem.MissingPermission)
		assert.Contains(t, problem.Detail, "read")
	})

	t.Run("tokens-31", func(t *testing.T) {
		s.makingAdministrators(t)
		s.wakingAdministrators(t)
	})
}

func (s *tokensServer) addRequest(role string) (apiRequest, string) {
	email := fmt.Sprintf("made-%d@tokens.example", s.people.Add(1))
	return apiRequest{http.MethodPost, "/admin/users", fmt.Sprintf(`{"email":%q,"display_name":"Made","password":"tokens-created-pass-1!","role":%q}`, email, role)}, email
}

func (s *tokensServer) leftHalfWay(t *testing.T, role string) (string, string) {
	t.Helper()
	ctx := context.Background()
	for _, statement := range []string{
		`CREATE FUNCTION tokens_refuse_credentials() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`,
		`CREATE TRIGGER tokens_refuse BEFORE INSERT OR UPDATE ON authentication_password_credentials FOR EACH ROW EXECUTE FUNCTION tokens_refuse_credentials()`,
	} {
		_, err := s.db.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
	request, email := s.addRequest(role)
	status, body := s.asSession(s.admin).send(t, request)
	for _, statement := range []string{`DROP TRIGGER tokens_refuse ON authentication_password_credentials`, `DROP FUNCTION tokens_refuse_credentials()`} {
		_, err := s.db.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
	require.NotEqual(t, http.StatusCreated, status, "the addition was meant to stop half way: %s", body)
	var listed struct {
		Items []struct {
			ID      string `json:"id"`
			Pending bool   `json:"pending"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(s.asSession(s.admin).expect(t, http.StatusOK, get("/admin/users?limit=200&q="+email)), &listed))
	require.Len(t, listed.Items, 1)
	require.True(t, listed.Items[0].Pending)
	return listed.Items[0].ID, request.body
}

func (s *tokensServer) makingAdministrators(t *testing.T) {
	administrator := s.asSession(s.admin)
	watch := []string{"/admin/users?limit=200"}
	victim := s.newPerson(t, "admin")
	viewer := s.newPerson(t, "viewer")
	maintainer := s.newPerson(t, "maintainer")
	sleeper := s.newPerson(t, "viewer")
	administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + sleeper.ID, `{"is_active":false}`})
	halfWayID, halfWayAdd := s.leftHalfWay(t, "admin")
	replacement := "tokens-replaced-pass-1!"

	refused := func() []apiRequest {
		fresh := func(role string) apiRequest { r, _ := s.addRequest(role); return r }
		return []apiRequest{
			fresh("admin"), fresh("Admin"), fresh(" admin "),
			{http.MethodPatch, "/admin/users/" + viewer.ID, `{"role":"admin"}`},
			{http.MethodPatch, "/admin/users/" + maintainer.ID, `{"role":"admin"}`},
			{http.MethodPatch, "/admin/users/" + sleeper.ID, `{"role":"admin","is_active":true}`},
			{http.MethodPost, "/admin/users/" + victim.ID + "/password", fmt.Sprintf(`{"password":%q}`, replacement)},
			{http.MethodPost, "/admin/users", halfWayAdd},
			{http.MethodPost, "/admin/users/" + halfWayID + "/password", fmt.Sprintf(`{"password":%q}`, replacement)},
		}
	}

	tokens := map[string]string{
		"admin":      s.mint(t, administrator, []string{"admin"}, 0).Token,
		"four scope": s.mint(t, administrator, []string{"read", "ingest", "project_sync", "admin"}, 0).Token,
	}
	for name, token := range tokens {
		before := s.snapshot(t, administrator, watch...)

		for _, request := range refused() {
			status, body := s.asToken(token).send(t, request)
			assert.Equal(t, http.StatusForbidden, status, "%s: %s %s %s", name, request.method, request.path, request.body)
			assert.Contains(t, string(body), "sign in", "%s: the reason says that one must sign in: %s", name, body)
			assert.Contains(t, string(body), "token", "%s: the reason says that a token cannot: %s", name, body)
		}

		assert.Equal(t, before, s.snapshot(t, administrator, watch...), name)
		assert.Equal(t, http.StatusOK, s.loginStatus(t, victim.Email, newPassword), "%s: the old password of the administrator still enters", name)
		assert.Equal(t, http.StatusUnauthorized, s.loginStatus(t, victim.Email, replacement), "%s: the new password does not", name)
	}

	byToken := s.asToken(tokens["admin"])
	byToken.expect(t, http.StatusCreated, func() apiRequest { r, _ := s.addRequest("viewer"); return r }())
	byToken.expect(t, http.StatusCreated, func() apiRequest { r, _ := s.addRequest("maintainer"); return r }())
	byToken.expect(t, http.StatusNoContent, apiRequest{http.MethodPost, "/admin/users/" + viewer.ID + "/password", `{"password":"tokens-given-pass-1!"}`})
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + maintainer.ID, `{"role":"viewer"}`})
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + viewer.ID, `{"role":"maintainer"}`})

	for _, request := range refused() {
		status, body := administrator.send(t, request)
		assert.Contains(t, []int{http.StatusOK, http.StatusCreated, http.StatusNoContent}, status, "the session of an administrator does it: %s %s: %s", request.method, request.path, body)
	}
	assert.Equal(t, http.StatusUnauthorized, s.loginStatus(t, victim.Email, newPassword), "the administrator replaced it")
	assert.Equal(t, http.StatusOK, s.loginStatus(t, victim.Email, replacement))
}

func (s *tokensServer) listTokenIDs(t *testing.T, c caller) []string {
	t.Helper()
	var ids []string
	for _, item := range s.listTokens(t, c) {
		ids = append(ids, item.ID)
	}
	return ids
}

func (s *tokensServer) rowsMentioning(t *testing.T, text string) int {
	t.Helper()
	ctx := context.Background()
	tables, err := s.db.QueryContext(ctx, "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'")
	require.NoError(t, err)
	var names []string
	for tables.Next() {
		var name string
		require.NoError(t, tables.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, tables.Err())
	require.NoError(t, tables.Close())
	total := 0
	for _, name := range names {
		var count int
		query := fmt.Sprintf(`SELECT count(*) FROM %q AS row WHERE row::text LIKE '%%' || $1 || '%%'`, name)
		require.NoError(t, s.db.QueryRowContext(ctx, query, text).Scan(&count), name)
		total += count
	}
	return total
}

func (s *tokensServer) setPassword(t *testing.T, email string, extra ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	args := append([]string{"user", "set-password", "--tenant", tenantSlug, "--email", email, "--password", temporaryPassword}, extra...)
	cmd := exec.CommandContext(ctx, serverBinary(t), args...)
	cmd.Env = []string{"GAVEL_DATABASE_URL=" + s.dsn, "HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH")}
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	require.NoError(t, cmd.Run(), output.String())
	return output.String()
}

func (s *tokensServer) wakingAdministrators(t *testing.T) {
	administrator := s.asSession(s.admin)
	watch := []string{"/admin/users?limit=200"}
	asleep := s.newPerson(t, "admin")
	administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + asleep.ID, `{"is_active":false}`})
	sleepingViewer := s.newPerson(t, "viewer")
	administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + sleepingViewer.ID, `{"is_active":false}`})
	sleepingMaintainer := s.newPerson(t, "maintainer")
	administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + sleepingMaintainer.ID, `{"is_active":false}`})
	unfinishedID, _ := s.leftHalfWay(t, "admin")
	awake := s.newPerson(t, "admin")
	otherAwake := s.newPerson(t, "admin")
	viewer := s.newPerson(t, "viewer")
	administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + viewer.ID, `{"is_active":false}`})
	require.Equal(t, http.StatusUnauthorized, s.loginStatus(t, asleep.Email, newPassword))

	refused := []apiRequest{
		{http.MethodPatch, "/admin/users/" + asleep.ID, `{"is_active":true}`},
		{http.MethodPatch, "/admin/users/" + asleep.ID, `{"role":"admin","is_active":true}`},
		{http.MethodPatch, "/admin/users/" + unfinishedID, `{"is_active":true}`},
		{http.MethodPatch, "/admin/users/" + sleepingViewer.ID, `{"role":"admin","is_active":false}`},
		{http.MethodPatch, "/admin/users/" + sleepingMaintainer.ID, `{"role":"admin","is_active":true}`},
		{http.MethodPost, "/admin/users/" + asleep.ID + "/password", `{"password":"tokens-replaced-pass-1!"}`},
	}
	for name, token := range map[string]string{
		"admin":      s.mint(t, administrator, []string{"admin"}, 0).Token,
		"four scope": s.mint(t, administrator, []string{"read", "ingest", "project_sync", "admin"}, 0).Token,
	} {
		before := s.snapshot(t, administrator, watch...)
		for _, request := range refused {
			status, body := s.asToken(token).send(t, request)
			assert.Equal(t, http.StatusForbidden, status, "%s: %s %s %s: %s", name, request.method, request.path, request.body, body)
		}
		assert.Equal(t, before, s.snapshot(t, administrator, watch...), name)
		assert.Equal(t, http.StatusUnauthorized, s.loginStatus(t, asleep.Email, newPassword), "%s: the sleeping administrator does not enter", name)
		assert.Equal(t, http.StatusUnauthorized, s.loginStatus(t, asleep.Email, "tokens-replaced-pass-1!"), name)
	}

	byToken := s.asToken(tokens31Admin(t, s))
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + awake.ID, `{"role":"admin"}`})
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + awake.ID, `{"role":"admin","is_active":true}`})
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + awake.ID, `{"role":"admin","is_active":false}`})
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + otherAwake.ID, `{"is_active":false}`})
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + viewer.ID, `{"is_active":true}`})
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + sleepingMaintainer.ID, `{"is_active":true}`})
	byToken.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + awake.ID, `{"role":"viewer"}`})

	administrator.expect(t, http.StatusOK, apiRequest{http.MethodPatch, "/admin/users/" + asleep.ID, `{"is_active":true}`})
	assert.Equal(t, http.StatusOK, s.loginStatus(t, asleep.Email, newPassword), "the session of an administrator wakes them and the old password enters")
}

func tokens31Admin(t *testing.T, s *tokensServer) string {
	t.Helper()
	return s.mint(t, s.asSession(s.admin), []string{"admin"}, 0).Token
}
