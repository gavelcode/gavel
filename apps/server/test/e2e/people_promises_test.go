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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

const (
	acctTemporary = "Temporary-Pass-1!"
	acctOwn       = "Personal-Pass-2026!"
	acctSecond    = "Second-Pass-2027!"
	acctFakeID    = "00000000-0000-4000-8000-000000000001"
	acctSeedAdmin = "admin@gavel.local"
	acctSeedPass  = "changeme"
)

var acctClient = &http.Client{
	Timeout: 60 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type acctRequest struct {
	method string
	path   string
	body   string
}

type acctReply struct {
	status int
	body   []byte
	header http.Header
}

func (r acctReply) text() string { return string(r.body) }

func (r acctReply) fields(t *testing.T) map[string]any {
	t.Helper()
	decoded := map[string]any{}
	require.NoError(t, json.Unmarshal(r.body, &decoded), "%d %s", r.status, r.body)
	return decoded
}

func (r acctReply) str(t *testing.T, key string) string {
	t.Helper()
	value, ok := r.fields(t)[key].(string)
	require.True(t, ok, "%q is not a string in %s", key, r.body)
	return value
}

func (r acctReply) session() *http.Cookie {
	for _, c := range (&http.Response{Header: r.header}).Cookies() {
		if c.Name == "gavel_session" && c.Value != "" {
			return c
		}
	}
	return nil
}

func (r acctReply) setCookies() []string { return r.header.Values("Set-Cookie") }

type acctListed struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	IsActive    bool   `json:"is_active"`
	Pending     bool   `json:"pending"`
}

type acctServer struct {
	url  string
	api  string
	dsn  string
	db   *database.DB
	log  *lockedBuffer
	orgs atomic.Int64
}

func startAcctServer(t *testing.T, env ...string) *acctServer {
	t.Helper()
	dsn, db := ownDatabase(t, "acct")
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	logs := &lockedBuffer{}
	cmd := exec.Command(serverBinary(t), "serve")
	cmd.Env = append([]string{
		"GAVEL_DATABASE_URL=" + dsn,
		"GAVEL_ADDR=" + addr,
		"GAVEL_SECURE_COOKIES=false",
		"GAVEL_ADMIN_PASSWORD=" + acctSeedPass,
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + os.Getenv("PATH"),
	}, env...)
	cmd.Stdout = logs
	cmd.Stderr = logs
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	url := "http://" + addr
	require.Eventually(t, func() bool {
		resp, err := acctClient.Get(url + "/api/v1/health")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 60*time.Second, 50*time.Millisecond, "the server answers /health: %s", logs)
	return &acctServer{url: url, api: url + "/api/v1", dsn: dsn, db: db, log: logs}
}

func (s *acctServer) call(t *testing.T, cookie *http.Cookie, bearer string, r acctRequest) acctReply {
	t.Helper()
	req, err := http.NewRequest(r.method, s.api+r.path, bytes.NewBufferString(r.body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := acctClient.Do(req)
	require.NoError(t, err, "%s %s", r.method, r.path)
	defer resp.Body.Close()
	var buf bytes.Buffer
	_, err = buf.ReadFrom(resp.Body)
	require.NoError(t, err)
	return acctReply{status: resp.StatusCode, body: buf.Bytes(), header: resp.Header}
}

func (s *acctServer) signIn(t *testing.T, tenant, email, password string) acctReply {
	t.Helper()
	body := map[string]string{"email": email, "password": password}
	if tenant != "" {
		body["tenant"] = tenant
	}
	encoded, err := json.Marshal(body)
	require.NoError(t, err)
	return s.call(t, nil, "", acctRequest{http.MethodPost, "/sessions", string(encoded)})
}

func (s *acctServer) operator(t *testing.T, args ...string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, serverBinary(t), args...)
	cmd.Env = []string{
		"GAVEL_DATABASE_URL=" + s.dsn,
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + os.Getenv("PATH"),
	}
	var out lockedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err == nil {
		return out.String(), 0
	}
	exitErr, ok := err.(*exec.ExitError)
	require.True(t, ok, "run %v: %v", args, err)
	return out.String(), exitErr.ExitCode()
}

func (s *acctServer) sql(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := s.db.ExecContext(context.Background(), query, args...)
	require.NoError(t, err, query)
}

func (s *acctServer) scalar(t *testing.T, query string, args ...any) string {
	t.Helper()
	var value string
	require.NoError(t, s.db.QueryRowContext(context.Background(), query, args...).Scan(&value), query)
	return value
}

func (s *acctServer) passwordHashes(t *testing.T) string {
	t.Helper()
	return s.scalar(t, "SELECT COALESCE(string_agg(user_id::text || password_hash, ',' ORDER BY user_id), '') FROM authentication_password_credentials")
}

type acctOrg struct {
	s     *acctServer
	slug  string
	admin acctPerson
	count atomic.Int64
}

type acctPerson struct {
	org      *acctOrg
	ID       string
	Email    string
	Password string
	Cookie   *http.Cookie
}

func (p acctPerson) send(t *testing.T, r acctRequest) acctReply {
	t.Helper()
	return p.org.s.call(t, p.Cookie, "", r)
}

func (p acctPerson) status(t *testing.T, r acctRequest) int {
	t.Helper()
	return p.send(t, r).status
}

func (p acctPerson) expect(t *testing.T, want int, r acctRequest) acctReply {
	t.Helper()
	reply := p.send(t, r)
	require.Equal(t, want, reply.status, "%s %s: %s", r.method, r.path, reply.body)
	return reply
}

func (p acctPerson) signIn(t *testing.T, password string) acctReply {
	t.Helper()
	return p.org.s.signIn(t, p.org.slug, p.Email, password)
}

func (p acctPerson) enters(t *testing.T) int {
	t.Helper()
	return p.signIn(t, p.Password).status
}

func (p acctPerson) me(t *testing.T) map[string]any {
	t.Helper()
	return p.expect(t, http.StatusOK, acctRequest{method: http.MethodGet, path: "/me"}).fields(t)
}

func (s *acctServer) newOrg(t *testing.T, label string) *acctOrg {
	t.Helper()
	org := &acctOrg{s: s, slug: fmt.Sprintf("%s%d", label, s.orgs.Add(1))}
	email := "boss@" + org.slug + ".test"
	out, code := s.operator(t, "tenant", "provision", "--slug", org.slug, "--display-name", org.slug,
		"--admin-email", email, "--admin-password", acctTemporary)
	require.Zero(t, code, out)
	org.admin = org.settle(t, acctPerson{org: org, Email: email, Password: acctTemporary})
	return org
}

func (o *acctOrg) settle(t *testing.T, p acctPerson) acctPerson {
	t.Helper()
	first := o.s.signIn(t, o.slug, p.Email, p.Password)
	require.Equal(t, http.StatusOK, first.status, first.text())
	cookie := first.session()
	require.NotNil(t, cookie)
	changed := o.s.call(t, cookie, "", acctRequest{http.MethodPost, "/me/password",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, p.Password, acctOwn)})
	require.Equal(t, http.StatusNoContent, changed.status, changed.text())
	second := o.s.signIn(t, o.slug, p.Email, acctOwn)
	require.Equal(t, http.StatusOK, second.status, second.text())
	return acctPerson{org: o, ID: second.str(t, "id"), Email: p.Email, Password: acctOwn, Cookie: second.session()}
}

func (o *acctOrg) invite(t *testing.T, role string) acctPerson {
	t.Helper()
	n := o.count.Add(1)
	return o.inviteAs(t, fmt.Sprintf("%s%d@%s.test", role, n, o.slug), role, fmt.Sprintf("Person %d", n))
}

func (o *acctOrg) inviteAs(t *testing.T, email, role, name string) acctPerson {
	t.Helper()
	reply := o.add(t, email, role, name)
	require.Equal(t, http.StatusCreated, reply.status, reply.text())
	return acctPerson{org: o, ID: reply.str(t, "id"), Email: email, Password: acctTemporary}
}

func (o *acctOrg) add(t *testing.T, email, role, name string) acctReply {
	t.Helper()
	body := map[string]string{"email": email, "display_name": name, "password": acctTemporary}
	if role != "\x00" {
		body["role"] = role
	}
	encoded, err := json.Marshal(body)
	require.NoError(t, err)
	return o.admin.send(t, acctRequest{http.MethodPost, "/admin/users", string(encoded)})
}

func (o *acctOrg) member(t *testing.T, role string) acctPerson {
	t.Helper()
	return o.settle(t, o.invite(t, role))
}

func (o *acctOrg) people(t *testing.T, query string) (int, []acctListed) {
	t.Helper()
	return o.peopleBy(t, o.admin, query)
}

func (o *acctOrg) peopleBy(t *testing.T, by acctPerson, query string) (int, []acctListed) {
	t.Helper()
	if !strings.Contains(query, "limit=") {
		query += "&limit=200"
	}
	reply := by.expect(t, http.StatusOK, acctRequest{method: http.MethodGet, path: "/admin/users?" + strings.TrimPrefix(query, "&")})
	var listed struct {
		Items []acctListed `json:"items"`
		Total int          `json:"total"`
	}
	require.NoError(t, json.Unmarshal(reply.body, &listed), reply.text())
	return listed.Total, listed.Items
}

func (o *acctOrg) listed(t *testing.T, id string) acctListed {
	t.Helper()
	return o.listedBy(t, o.admin, id)
}

func (o *acctOrg) listedBy(t *testing.T, by acctPerson, id string) acctListed {
	t.Helper()
	_, items := o.peopleBy(t, by, "")
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	require.FailNow(t, "the person is not in the list", id)
	return acctListed{}
}

func (o *acctOrg) activeAdmins(t *testing.T) int {
	t.Helper()
	_, items := o.people(t, "")
	n := 0
	for _, item := range items {
		if item.Role == "admin" && item.IsActive && !item.Pending {
			n++
		}
	}
	return n
}

func (o *acctOrg) setRole(t *testing.T, by acctPerson, id, role string) acctReply {
	t.Helper()
	return by.send(t, acctRequest{http.MethodPatch, "/admin/users/" + id, fmt.Sprintf(`{"role":%q}`, role)})
}

func (o *acctOrg) pendingPerson(t *testing.T, role string) acctPerson {
	t.Helper()
	email := fmt.Sprintf("pending%d@%s.test", o.count.Add(1), o.slug)
	o.s.sql(t, `CREATE FUNCTION acct_refuse_credentials() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`)
	o.s.sql(t, `CREATE TRIGGER acct_refuse BEFORE INSERT OR UPDATE ON authentication_password_credentials FOR EACH ROW EXECUTE FUNCTION acct_refuse_credentials()`)
	reply := o.add(t, email, role, "Pending")
	o.s.sql(t, `DROP TRIGGER acct_refuse ON authentication_password_credentials`)
	o.s.sql(t, `DROP FUNCTION acct_refuse_credentials()`)
	require.NotEqual(t, http.StatusCreated, reply.status, "the addition was meant to stop half way: %s", reply.body)
	_, items := o.people(t, "&q="+email)
	require.Len(t, items, 1, "the person that was left half way must be in the list")
	require.True(t, items[0].Pending, "%+v", items[0])
	return acctPerson{org: o, ID: items[0].ID, Email: email, Password: acctTemporary}
}

func (p acctPerson) snapshot(t *testing.T, paths ...string) string {
	t.Helper()
	var all strings.Builder
	for _, path := range paths {
		reply := p.send(t, acctRequest{method: http.MethodGet, path: path})
		fmt.Fprintf(&all, "%d %s\n", reply.status, reply.body)
	}
	return all.String()
}

func countAdmins(t *testing.T, people ...acctPerson) int {
	t.Helper()
	n := 0
	for _, p := range people {
		if p.me(t)["role"] == "admin" {
			n++
		}
	}
	return n
}

type acctMatrix struct {
	org        *acctOrg
	maintainer acctPerson
	viewer     acctPerson
	target     acctPerson
	targetKey  string
	projectID  string
	runID      string
	commit     string
	pleadingID string
	space      string
}

const (
	acctGate     = `{"rules":[{"subtype":"code_quality","strategy":{"type":"zero_tolerance"}}]}`
	acctOpenRun  = `{"project_id":%q,"commit_sha":%q,"branch":"main"}`
	acctSource   = `{"files":[{"path":"a.go","content":"package a"}]}`
	acctPleading = `{"number":%d,"title":%q,"petitioner":"p","source_branch":"feature","target_branch":"main","commit_sha":%q,"run_branch":"main"}`
)

func (p acctPerson) projectOf(t *testing.T, key string) string {
	t.Helper()
	reply := p.send(t, acctRequest{http.MethodPost, "/projects", fmt.Sprintf(`{"key":%q,"name":%q,"target_pattern":"//..."}`, key, key)})
	require.Equal(t, http.StatusCreated, reply.status, reply.text())
	return reply.str(t, "project_id")
}

func (p acctPerson) submittedRun(t *testing.T, projectID, commit string, finalize bool) string {
	t.Helper()
	opened := p.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/casefiles", fmt.Sprintf(acctOpenRun, projectID, commit)})
	id := opened.str(t, "case_file_id")
	p.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/casefiles/" + id + "/evidence", findingsEvidence("people-" + commit)})
	p.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/casefiles/" + id + "/source", acctSource})
	if finalize {
		p.expect(t, http.StatusOK, acctRequest{http.MethodPost, "/casefiles/" + id + "/finalize", `{"tests":"passed"}`})
	}
	return id
}

func (s *acctServer) newMatrix(t *testing.T) *acctMatrix {
	t.Helper()
	org := s.newOrg(t, "matrix")
	m := &acctMatrix{org: org, targetKey: "pay", commit: "people-commit-1", space: "people-space"}
	m.maintainer = org.member(t, "maintainer")
	m.viewer = org.member(t, "viewer")
	m.target = org.member(t, "maintainer")
	m.projectID = org.admin.projectOf(t, m.targetKey)
	m.runID = org.admin.submittedRun(t, m.projectID, m.commit, true)
	filed := org.admin.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/projects/pay/pleadings", fmt.Sprintf(acctPleading, 1, "people-pleading", m.commit)})
	m.pleadingID = filed.str(t, "pleading_id")
	org.admin.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/gavelspaces", fmt.Sprintf(`{"name":%q}`, m.space)})
	org.admin.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/gavelspaces/" + m.space + "/projects", fmt.Sprintf(`{"project_id":%q}`, m.projectID)})
	return m
}

func (m *acctMatrix) refused(t *testing.T, who acctPerson, requests []acctRequest) {
	t.Helper()
	for _, r := range requests {
		reply := who.send(t, r)
		assert.Equal(t, http.StatusForbidden, reply.status, "%s %s as %s: %s", r.method, r.path, who.Email, reply.body)
	}
}

func (m *acctMatrix) withoutRight(t *testing.T, requests []acctRequest, watch ...string) {
	t.Helper()
	before := m.org.admin.snapshot(t, watch...)
	for _, who := range []acctPerson{m.maintainer, m.viewer} {
		m.refused(t, who, requests)
	}
	assert.Equal(t, before, m.org.admin.snapshot(t, watch...), "a refused request changed nothing")
}

func TestServer_PeoplePromises(t *testing.T) {
	s := startAcctServer(t)
	m := s.newMatrix(t)
	admin := m.org.admin

	t.Run("people-01", func(t *testing.T) {
		email := fmt.Sprintf("added-by-nobody@%s.test", m.org.slug)
		request := acctRequest{http.MethodPost, "/admin/users", fmt.Sprintf(`{"email":%q,"display_name":"X","password":%q,"role":"viewer"}`, email, acctTemporary)}
		before, _ := m.org.people(t, "")

		m.withoutRight(t, []acctRequest{request}, "/admin/users")

		total, _ := m.org.people(t, "&q=added-by-nobody")
		assert.Zero(t, total)
		admin.expect(t, http.StatusCreated, request)
		after, _ := m.org.people(t, "")
		assert.Equal(t, before+1, after)
	})

	t.Run("people-02", func(t *testing.T) {
		subject := m.org.member(t, "maintainer")
		sleeper := m.org.member(t, "viewer")
		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + sleeper.ID, `{"is_active":false}`})
		for _, who := range []acctPerson{m.maintainer, m.viewer} {
			role := who.me(t)["role"]
			requests := []acctRequest{
				{http.MethodPatch, "/admin/users/" + who.ID, `{"role":"admin"}`},
				{http.MethodPatch, "/admin/users/" + subject.ID, `{"role":"admin"}`},
				{http.MethodPatch, "/admin/users/" + subject.ID, `{"role":"viewer"}`},
				{http.MethodPatch, "/admin/users/" + subject.ID, `{"is_active":false}`},
				{http.MethodPatch, "/admin/users/" + sleeper.ID, `{"is_active":true}`},
			}
			m.refused(t, who, requests)
			assert.Equal(t, role, who.me(t)["role"], "GET /me says the same role")
		}
		assert.Equal(t, "maintainer", m.org.listed(t, subject.ID).Role)
		assert.True(t, m.org.listed(t, subject.ID).IsActive)
		assert.False(t, m.org.listed(t, sleeper.ID).IsActive)

		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + subject.ID, `{"role":"viewer"}`})
		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + sleeper.ID, `{"is_active":true}`})
		assert.Equal(t, "viewer", m.org.listed(t, subject.ID).Role)
		assert.True(t, m.org.listed(t, sleeper.ID).IsActive)
	})

	t.Run("people-03", func(t *testing.T) {
		request := acctRequest{http.MethodPost, "/admin/users/" + admin.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctSecond)}

		m.refused(t, m.maintainer, []acctRequest{request})
		m.refused(t, m.viewer, []acctRequest{request})

		assert.Equal(t, http.StatusOK, admin.enters(t), "the old password of the administrator still enters")
		assert.Equal(t, http.StatusUnauthorized, admin.signIn(t, acctSecond).status, "the password that was refused does not enter")
		subject := m.org.member(t, "viewer")
		admin.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/admin/users/" + subject.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctSecond)})
		assert.Equal(t, http.StatusOK, subject.signIn(t, acctSecond).status, "an administrator can")
	})

	t.Run("people-04", func(t *testing.T) {
		request := acctRequest{method: http.MethodGet, path: "/admin/users"}
		for _, who := range []acctPerson{m.maintainer, m.viewer} {
			reply := who.send(t, request)
			assert.Equal(t, http.StatusForbidden, reply.status, reply.text())
			assert.NotContains(t, reply.text(), "@")
		}
		seen := admin.expect(t, http.StatusOK, request)
		assert.Contains(t, seen.text(), m.maintainer.Email)
		assert.Contains(t, seen.text(), m.viewer.Email)
	})

	t.Run("people-05", func(t *testing.T) {
		tokens := acctRequest{method: http.MethodGet, path: "/admin/users/" + m.target.ID + "/tokens"}
		m.target.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/me/tokens", `{"name":"people-05","scopes":["read"]}`})
		for _, who := range []acctPerson{m.maintainer, m.viewer} {
			reply := who.send(t, tokens)
			assert.Equal(t, http.StatusForbidden, reply.status, reply.text())
			assert.NotContains(t, reply.text(), "people-05")
		}
		seen := admin.expect(t, http.StatusOK, tokens)
		assert.Contains(t, seen.text(), "people-05")
	})

	t.Run("people-06", func(t *testing.T) {
		target := m.org.member(t, "maintainer")
		minted := target.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/me/tokens", `{"name":"people-06","scopes":["read"]}`})
		token := minted.str(t, "token")
		works := func() int {
			return s.call(t, nil, token, acctRequest{method: http.MethodGet, path: "/me"}).status
		}
		require.Equal(t, http.StatusOK, works())
		revoke := acctRequest{method: http.MethodDelete, path: "/admin/users/" + target.ID + "/tokens"}

		m.refused(t, m.maintainer, []acctRequest{revoke})
		m.refused(t, m.viewer, []acctRequest{revoke})

		assert.Equal(t, http.StatusOK, works(), "those tokens still work")
		done := admin.expect(t, http.StatusOK, revoke)
		assert.EqualValues(t, 1, done.fields(t)["revoked"])
		assert.Equal(t, http.StatusUnauthorized, works(), "an administrator can")
	})

	t.Run("people-07", func(t *testing.T) {
		runID := m.maintainer.submittedRun(t, m.projectID, "people-commit-07", false)
		watch := []string{"/casefiles?project_id=" + m.projectID, "/casefiles/" + runID, "/casefiles/" + runID + "/source?path=b.go", "/projects/pay/casefiles"}
		requests := []acctRequest{
			{http.MethodPost, "/casefiles", fmt.Sprintf(acctOpenRun, m.projectID, "people-commit-07b")},
			{http.MethodPost, "/casefiles/" + runID + "/evidence", findingsEvidence("people-07-other")},
			{http.MethodPost, "/casefiles/" + runID + "/finalize", `{"tests":"passed"}`},
			{http.MethodPost, "/casefiles/" + runID + "/source", `{"files":[{"path":"b.go","content":"package b"}]}`},
		}
		before := admin.snapshot(t, watch...)

		m.refused(t, m.viewer, requests)

		assert.Equal(t, before, admin.snapshot(t, watch...), "nothing was stored")
		m.maintainer.expect(t, http.StatusCreated, requests[0])
		m.maintainer.expect(t, http.StatusCreated, requests[1])
		m.maintainer.expect(t, http.StatusNoContent, requests[3])
		m.maintainer.expect(t, http.StatusOK, requests[2])
		assert.NotEqual(t, before, admin.snapshot(t, watch...), "the same requests store something when a maintainer sends them")
	})

	t.Run("people-08", func(t *testing.T) {
		request := acctRequest{http.MethodPost, "/projects/pay/pleadings", fmt.Sprintf(acctPleading, 8, "people-08", m.commit)}
		watch := []string{"/projects/pay/pleadings", "/pleadings"}
		before := admin.snapshot(t, watch...)

		m.refused(t, m.viewer, []acctRequest{request})

		assert.Equal(t, before, admin.snapshot(t, watch...))
		m.maintainer.expect(t, http.StatusCreated, request)
		assert.Contains(t, admin.snapshot(t, watch...), "people-08")
	})

	t.Run("people-09", func(t *testing.T) {
		m.org.admin.projectOf(t, "gated")
		requests := []acctRequest{
			{http.MethodPut, "/projects/gated/quality-gate", acctGate},
			{http.MethodPut, "/projects/gated/default-branch", `{"default_branch":"trunk"}`},
			{http.MethodPut, "/projects/gated/languages", `{"languages":["go"]}`},
		}
		before := admin.snapshot(t, "/projects/gated")

		m.withoutRight(t, requests, "/projects/gated")

		for _, r := range requests {
			admin.expect(t, http.StatusNoContent, r)
		}
		assert.NotEqual(t, before, admin.snapshot(t, "/projects/gated"), "an administrator changes the project with the same requests")
	})

	t.Run("people-10", func(t *testing.T) {
		admin.projectOf(t, "ungated")
		requests := []acctRequest{
			{http.MethodPost, "/projects", `{"key":"people-10","name":"People 10","target_pattern":"//..."}`},
			{http.MethodPost, "/projects/ungated/quality-gate", acctGate},
		}

		m.withoutRight(t, requests, "/projects", "/projects/ungated")

		admin.expect(t, http.StatusCreated, requests[0])
		admin.expect(t, http.StatusCreated, requests[1])
	})

	t.Run("people-11", func(t *testing.T) {
		other := admin.projectOf(t, "space-mate")
		held := admin.projectOf(t, "space-held")
		admin.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/gavelspaces", `{"name":"people-doomed"}`})
		admin.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/gavelspaces/people-doomed/projects", fmt.Sprintf(`{"project_id":%q}`, held)})
		requests := []acctRequest{
			{http.MethodPost, "/gavelspaces", `{"name":"people-born"}`},
			{http.MethodPost, "/gavelspaces/people-doomed/declaration", `{"project_keys":["space-held"]}`},
			{http.MethodPost, "/gavelspaces/people-doomed/projects", fmt.Sprintf(`{"project_id":%q}`, other)},
			{http.MethodDelete, "/gavelspaces/people-doomed/projects/" + held, ""},
			{http.MethodDelete, "/gavelspaces/people-doomed", ""},
		}

		m.withoutRight(t, requests, "/gavelspaces", "/gavelspaces/people-doomed")

		admin.expect(t, http.StatusCreated, requests[0])
		admin.expect(t, http.StatusNoContent, requests[2])
		admin.expect(t, http.StatusNoContent, requests[3])
		admin.expect(t, http.StatusNoContent, requests[4])
		assert.Contains(t, admin.snapshot(t, "/gavelspaces"), "people-born")
		assert.NotContains(t, admin.snapshot(t, "/gavelspaces"), "people-doomed")
	})

	t.Run("people-12", func(t *testing.T) {
		org := s.newOrg(t, "last")
		only := org.admin
		require.Equal(t, 1, org.activeAdmins(t))

		refused := org.setRole(t, only, only.ID, "viewer")

		assert.Equal(t, http.StatusConflict, refused.status, refused.text())
		assert.Equal(t, "admin", org.listed(t, only.ID).Role)
		assert.Equal(t, "admin", only.me(t)["role"])

		second := org.member(t, "admin")
		allowed := org.setRole(t, only, second.ID, "viewer")
		require.Equal(t, http.StatusOK, allowed.status, "with another administrator the same request is allowed: %s", allowed.text())
		require.Equal(t, http.StatusOK, org.setRole(t, only, second.ID, "admin").status)

		for round := 0; round < 5; round++ {
			start := make(chan struct{})
			var wg sync.WaitGroup
			outcomes := make([]int, 2)
			for i, pair := range [][2]acctPerson{{only, second}, {second, only}} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					outcomes[i] = org.setRole(t, pair[0], pair[1].ID, "viewer").status
				}()
			}
			close(start)
			wg.Wait()

			wins := 0
			for _, status := range outcomes {
				if status == http.StatusOK {
					wins++
				} else {
					assert.Contains(t, []int{http.StatusConflict, http.StatusForbidden}, status)
				}
			}
			assert.Equal(t, 1, wins, "round %d: %v", round, outcomes)
			keeper := only
			if second.me(t)["role"] == "admin" {
				keeper = second
			}
			require.Equal(t, 1, countAdmins(t, only, second), "round %d: %v", round, outcomes)
			for _, id := range []string{only.ID, second.ID} {
				require.Equal(t, http.StatusOK, org.setRole(t, keeper, id, "admin").status)
			}
		}
	})

	t.Run("people-13", func(t *testing.T) {
		org := s.newOrg(t, "last")
		only := org.admin

		refused := only.send(t, acctRequest{http.MethodPatch, "/admin/users/" + only.ID, `{"is_active":false}`})

		assert.Equal(t, http.StatusConflict, refused.status, refused.text())
		assert.True(t, org.listed(t, only.ID).IsActive)
		assert.Equal(t, http.StatusOK, only.enters(t), "they still enter")

		second := org.member(t, "admin")
		allowed := only.send(t, acctRequest{http.MethodPatch, "/admin/users/" + second.ID, `{"is_active":false}`})
		assert.Equal(t, http.StatusOK, allowed.status, "with another administrator the same request is allowed: %s", allowed.text())
		assert.False(t, org.listed(t, second.ID).IsActive)
	})

	t.Run("people-14", func(t *testing.T) {
		org := s.newOrg(t, "pend")
		boss := org.admin
		pending := org.pendingPerson(t, "admin")
		require.Equal(t, 1, org.activeAdmins(t))

		demote := org.setRole(t, boss, boss.ID, "viewer")
		deactivate := boss.send(t, acctRequest{http.MethodPatch, "/admin/users/" + boss.ID, `{"is_active":false}`})

		assert.Equal(t, http.StatusConflict, demote.status, demote.text())
		assert.Equal(t, http.StatusConflict, deactivate.status, deactivate.text())
		assert.Equal(t, "admin", org.listed(t, boss.ID).Role)
		assert.True(t, org.listed(t, boss.ID).IsActive)

		boss.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/admin/users/" + pending.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctTemporary)})
		allowed := org.setRole(t, boss, boss.ID, "viewer")
		assert.Equal(t, http.StatusOK, allowed.status, "once the other has a password the same request is allowed: %s", allowed.text())
	})

	t.Run("people-15", func(t *testing.T) {
		person := m.org.member(t, "maintainer")
		bystander := m.org.member(t, "maintainer")
		require.Equal(t, http.StatusOK, person.status(t, acctRequest{method: http.MethodGet, path: "/me"}))

		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + person.ID, `{"is_active":false}`})

		assert.Equal(t, http.StatusUnauthorized, person.status(t, acctRequest{method: http.MethodGet, path: "/me"}))
		assert.Equal(t, http.StatusOK, bystander.status(t, acctRequest{method: http.MethodGet, path: "/me"}))
	})

	t.Run("people-16", func(t *testing.T) {
		person := m.org.member(t, "viewer")
		before := person.signIn(t, person.Password)
		require.Equal(t, http.StatusOK, before.status)
		require.NotNil(t, before.session())

		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + person.ID, `{"is_active":false}`})

		after := person.signIn(t, person.Password)
		assert.Equal(t, http.StatusUnauthorized, after.status, after.text())
		assert.Nil(t, after.session())
		assert.Empty(t, after.setCookies())
	})

	t.Run("people-17", func(t *testing.T) {
		person := m.org.member(t, "viewer")
		require.Equal(t, http.StatusOK, person.status(t, acctRequest{method: http.MethodGet, path: "/me"}))

		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + person.ID, `{"is_active":false}`})
		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + person.ID, `{"is_active":true}`})

		assert.Equal(t, http.StatusUnauthorized, person.status(t, acctRequest{method: http.MethodGet, path: "/me"}))
		fresh := person.signIn(t, person.Password)
		require.Equal(t, http.StatusOK, fresh.status, "the person is active again and signs in")
		assert.Equal(t, http.StatusOK, m.org.s.call(t, fresh.session(), "", acctRequest{method: http.MethodGet, path: "/me"}).status)
	})

	t.Run("people-18", func(t *testing.T) {
		org := s.newOrg(t, "demote")
		second := org.member(t, "admin")
		require.Equal(t, http.StatusOK, second.status(t, acctRequest{method: http.MethodGet, path: "/admin/users"}))

		org.setRole(t, org.admin, second.ID, "viewer")

		assert.Equal(t, http.StatusForbidden, second.status(t, acctRequest{method: http.MethodGet, path: "/admin/users"}))
		assert.Equal(t, "viewer", second.me(t)["role"])
	})

	t.Run("people-19", func(t *testing.T) {
		email := fmt.Sprintf("roleless@%s.test", m.org.slug)
		for _, role := range []string{"", "owner"} {
			reply := m.org.add(t, email, role, "Roleless")
			assert.Equal(t, http.StatusBadRequest, reply.status, "role %q: %s", role, reply.text())
			assert.Contains(t, reply.text(), "role")
			total, _ := m.org.people(t, "&q=roleless")
			assert.Zero(t, total, "role %q created nobody", role)
		}
		created := m.org.add(t, email, "viewer", "Roleless")
		assert.Equal(t, http.StatusCreated, created.status, "the same person with a role that exists is added: %s", created.text())
	})

	t.Run("people-20", func(t *testing.T) {
		person := m.org.invite(t, "maintainer")

		first := person.signIn(t, person.Password)

		require.Equal(t, http.StatusOK, first.status, first.text())
		assert.Equal(t, true, first.fields(t)["must_change_password"])
		settled := m.org.settle(t, person)
		assert.Equal(t, false, settled.me(t)["must_change_password"], "after changing it, it is not asked again")
	})

	t.Run("people-21", func(t *testing.T) {
		email := fmt.Sprintf("norole@%s.test", m.org.slug)

		reply := m.org.add(t, email, "\x00", "No Role")

		require.Equal(t, http.StatusCreated, reply.status, reply.text())
		assert.Equal(t, "viewer", reply.str(t, "role"))
		assert.Equal(t, "viewer", m.org.listed(t, reply.str(t, "id")).Role)
	})

	t.Run("people-22", func(t *testing.T) {
		reads := []struct{ path, shows string }{
			{"/projects", "pay"},
			{"/projects/pay", "pay"},
			{"/projects/pay/casefiles", m.runID},
			{"/projects/pay/baseline", ""},
			{"/projects/pay/pleadings", "people-pleading"},
			{"/casefiles?project_id=" + m.projectID, m.runID},
			{"/casefiles/" + m.runID, m.runID},
			{"/casefiles/" + m.runID + "/source?path=a.go", "package a"},
			{"/findings", `"project_key":"pay"`},
			{"/findings/history?gavelspace=" + m.space, ""},
			{"/search?q=pay", "pay"},
			{"/pleadings", "people-pleading"},
			{"/pleadings/" + m.pleadingID, "people-pleading"},
			{"/gavelspaces", m.space},
			{"/gavelspaces/" + m.space, "pay"},
		}
		for _, read := range reads {
			reply := m.viewer.send(t, acctRequest{method: http.MethodGet, path: read.path})
			assert.Equal(t, http.StatusOK, reply.status, "%s: %s", read.path, reply.body)
			assert.Contains(t, reply.text(), read.shows, read.path)
		}
	})

	t.Run("people-23", func(t *testing.T) {
		project := admin.projectOf(t, "maintained")
		opened := m.maintainer.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/casefiles", fmt.Sprintf(acctOpenRun, project, "people-commit-23")})
		runID := opened.str(t, "case_file_id")
		m.maintainer.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/casefiles/" + runID + "/evidence", findingsEvidence("people-23")})
		m.maintainer.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/casefiles/" + runID + "/source", acctSource})
		m.maintainer.expect(t, http.StatusOK, acctRequest{http.MethodPost, "/casefiles/" + runID + "/finalize", `{"tests":"passed"}`})
		m.maintainer.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/projects/maintained/pleadings", fmt.Sprintf(acctPleading, 23, "people-23", "people-commit-23")})

		assert.Contains(t, admin.snapshot(t, "/projects/maintained/casefiles"), runID)
		assert.Contains(t, admin.snapshot(t, "/projects/maintained/pleadings"), "people-23")
	})

	t.Run("people-24", func(t *testing.T) {
		org := s.newOrg(t, "both")
		only := org.admin
		both := acctRequest{http.MethodPatch, "/admin/users/" + only.ID, `{"role":"viewer","is_active":false}`}

		refused := only.send(t, both)

		assert.Equal(t, http.StatusConflict, refused.status, refused.text())
		listed := org.listed(t, only.ID)
		assert.Equal(t, "admin", listed.Role)
		assert.True(t, listed.IsActive)
		assert.Equal(t, http.StatusOK, only.enters(t))

		second := org.member(t, "admin")
		allowed := second.send(t, both)
		assert.Equal(t, http.StatusOK, allowed.status, "with another administrator the same body is allowed: %s", allowed.text())
		listed = org.listedBy(t, second, only.ID)
		assert.Equal(t, "viewer", listed.Role)
		assert.False(t, listed.IsActive)
	})

	t.Run("people-25", func(t *testing.T) {
		org := s.newOrg(t, "dup")
		email := fmt.Sprintf("twice@%s.test", org.slug)
		first := org.add(t, email, "viewer", "Twice")
		require.Equal(t, http.StatusCreated, first.status, first.text())

		second := org.add(t, strings.ToUpper(email), "viewer", "Twice")

		assert.Equal(t, http.StatusConflict, second.status, second.text())
		assert.Contains(t, second.text(), "email already in use")
		total, _ := org.people(t, "&q=twice")
		assert.Equal(t, 1, total)
	})

	t.Run("people-26", func(t *testing.T) {
		org := s.newOrg(t, "pend")
		pending := org.pendingPerson(t, "maintainer")
		require.False(t, org.listed(t, pending.ID).IsActive)

		refused := org.admin.send(t, acctRequest{http.MethodPatch, "/admin/users/" + pending.ID, `{"is_active":true}`})

		assert.Equal(t, http.StatusConflict, refused.status, refused.text())
		assert.Contains(t, refused.text(), "no password yet")
		assert.False(t, org.listed(t, pending.ID).IsActive)
		org.admin.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/admin/users/" + pending.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctTemporary)})
		org.admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + pending.ID, `{"is_active":true}`})
		assert.True(t, org.listed(t, pending.ID).IsActive)
		assert.Equal(t, http.StatusOK, pending.enters(t))
	})

	t.Run("people-27", func(t *testing.T) {
		org := s.newOrg(t, "rename")
		person := org.member(t, "maintainer")
		minted := person.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/me/tokens", `{"name":"people-27","scopes":["read"]}`})
		token := minted.str(t, "token")
		renamed := fmt.Sprintf("renamed@%s.test", org.slug)
		tokenStatus := func() int {
			return s.call(t, nil, token, acctRequest{method: http.MethodGet, path: "/me"}).status
		}
		require.Equal(t, http.StatusOK, tokenStatus())

		out, code := s.operator(t, "user", "change-email", "--tenant", org.slug, "--email", person.Email, "--new-email", renamed)

		require.Zero(t, code, out)
		assert.Equal(t, renamed, person.me(t)["email"], "the cookie still works and says the new email")
		assert.Equal(t, http.StatusOK, tokenStatus(), "the token still works")
		assert.Equal(t, http.StatusUnauthorized, s.signIn(t, org.slug, person.Email, person.Password).status, "the old email does not sign in")
		assert.Equal(t, http.StatusOK, s.signIn(t, org.slug, renamed, person.Password).status, "the new email signs in")
	})

	t.Run("people-28", func(t *testing.T) {
		org := s.newOrg(t, "rename")
		person := org.member(t, "maintainer")
		other := org.member(t, "viewer")
		before := org.admin.snapshot(t, "/admin/users")

		for _, bad := range []string{"ana", "ana@", other.Email, strings.ToUpper(other.Email)} {
			out, code := s.operator(t, "user", "change-email", "--tenant", org.slug, "--email", person.Email, "--new-email", bad)
			assert.NotZero(t, code, "%q: %s", bad, out)
		}

		assert.Equal(t, before, org.admin.snapshot(t, "/admin/users"), "nothing changed")
		assert.Equal(t, http.StatusOK, person.enters(t), "the old email still signs in")
		free := fmt.Sprintf("free@%s.test", org.slug)
		out, code := s.operator(t, "user", "change-email", "--tenant", org.slug, "--email", person.Email, "--new-email", free)
		assert.Zero(t, code, "a valid email that nobody has is accepted: %s", out)
		assert.Equal(t, http.StatusOK, s.signIn(t, org.slug, free, person.Password).status)
	})

	t.Run("people-29", func(t *testing.T) {
		org := s.newOrg(t, "find")
		org.inviteAs(t, "ana@y.test", "viewer", "Zed")
		org.inviteAs(t, "zz@y.test", "viewer", "Joana Diaz")
		org.inviteAs(t, "bob@y.test", "viewer", "Bob")

		for _, q := range []string{"ANA", "ana", "Ana"} {
			total, items := org.people(t, "&q="+q)
			assert.Equal(t, 2, total, q)
			require.Len(t, items, 2, q)
			assert.Equal(t, "ana@y.test", items[0].Email, "the list goes by email")
			assert.Equal(t, "zz@y.test", items[1].Email)
		}
		total, items := org.people(t, "&q=ANA&limit=1")
		assert.Equal(t, 2, total, "total counts all that match")
		require.Len(t, items, 1)
		assert.Equal(t, "ana@y.test", items[0].Email)
		everyone, _ := org.people(t, "")
		assert.Equal(t, 4, everyone, "the search left somebody out")
	})

	t.Run("people-30", func(t *testing.T) {
		viewer := m.org.member(t, "viewer")

		viewer.expect(t, http.StatusOK, acctRequest{method: http.MethodGet, path: "/me/tokens"})
		minted := viewer.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/me/tokens", `{"name":"people-30","scopes":["read"]}`})
		viewer.expect(t, http.StatusNoContent, acctRequest{method: http.MethodDelete, path: "/me/tokens/" + minted.str(t, "id")})
		viewer.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/me/password", fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, viewer.Password, acctSecond)})
		again := m.org.s.signIn(t, m.org.slug, viewer.Email, acctSecond)
		require.Equal(t, http.StatusOK, again.status)
		viewer.Cookie = again.session()
		viewer.expect(t, http.StatusNoContent, acctRequest{method: http.MethodDelete, path: "/sessions/current"})
		assert.Equal(t, http.StatusUnauthorized, viewer.status(t, acctRequest{method: http.MethodGet, path: "/me"}))
	})
}
