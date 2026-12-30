//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

type contractOperation struct {
	method string
	path   string
}

func (o contractOperation) String() string { return o.method + " " + o.path }

func contractOperations(t *testing.T) []contractOperation {
	t.Helper()
	root := filepath.Join(projectRoot(t), "openapi", "v1")
	var top struct {
		Paths map[string]map[string]string `yaml:"paths"`
	}
	readYAML(t, filepath.Join(root, "openapi.yaml"), &top)
	var operations []contractOperation
	for path, item := range top.Paths {
		file, pointer, found := strings.Cut(item["$ref"], "#")
		require.True(t, found, "%s: %v", path, item)
		var document map[string]any
		readYAML(t, filepath.Join(root, file), &document)
		node := any(document)
		for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			node = node.(map[string]any)[part]
		}
		for method := range node.(map[string]any) {
			switch method {
			case "get", "post", "put", "patch", "delete":
				operations = append(operations, contractOperation{strings.ToUpper(method), path})
			}
		}
	}
	return operations
}

func readYAML(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(raw, into), path)
}

var placeholder = regexp.MustCompile(`\{[^}]+\}`)

func (o contractOperation) request(body string) acctRequest {
	r := acctRequest{method: o.method, path: placeholder.ReplaceAllString(o.path, acctFakeID)}
	if o.method == http.MethodPost || o.method == http.MethodPut || o.method == http.MethodPatch {
		r.body = body
	}
	return r
}

func (o contractOperation) is(method, path string) bool { return o.method == method && o.path == path }

func (p acctPerson) wrongPasswords(t *testing.T, times int) {
	t.Helper()
	for i := 0; i < times; i++ {
		reply := p.signIn(t, p.Password+"-wrong")
		require.Equal(t, http.StatusUnauthorized, reply.status, reply.text())
	}
}

func (p acctPerson) closeAccount(t *testing.T) {
	t.Helper()
	p.wrongPasswords(t, 10)
	require.Equal(t, http.StatusUnauthorized, p.enters(t), "ten wrong ones close the account")
}

func (s *acctServer) callWith(t *testing.T, cookie *http.Cookie, bearer string, headers http.Header, r acctRequest) acctReply {
	t.Helper()
	req, err := http.NewRequest(r.method, s.api+r.path, bytes.NewBufferString(r.body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	for name, values := range headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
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

func (s *acctServer) rawSignIn(t *testing.T, body string) acctReply {
	t.Helper()
	return s.call(t, nil, "", acctRequest{http.MethodPost, "/sessions", body})
}

func TestServer_LoginPromises(t *testing.T) {
	s := startAcctServer(t)
	org := s.newOrg(t, "login")
	admin := org.admin
	me := acctRequest{method: http.MethodGet, path: "/me"}

	t.Run("login-01", func(t *testing.T) {
		person := org.member(t, "viewer")
		for _, password := range []string{"not-the-password", "", person.Password + " "} {
			reply := person.signIn(t, password)
			assert.Contains(t, []int{http.StatusUnauthorized, http.StatusBadRequest}, reply.status, "%q: %s", password, reply.body)
			assert.Nil(t, reply.session(), "%q opened a session", password)
			assert.Empty(t, reply.setCookies(), "%q", password)
		}
		right := person.signIn(t, person.Password)
		assert.Equal(t, http.StatusOK, right.status)
		assert.NotNil(t, right.session(), "the right password opens one")
	})

	t.Run("login-02", func(t *testing.T) {
		operations := contractOperations(t)
		require.Greater(t, len(operations), 35, "the contract was read: %v", operations)
		open := 0
		credentials := map[string]func(*acctServer, acctRequest) acctReply{
			"none": func(s *acctServer, r acctRequest) acctReply { return s.call(t, nil, "", r) },
			"invented cookie": func(s *acctServer, r acctRequest) acctReply {
				return s.call(t, &http.Cookie{Name: "gavel_session", Value: strings.Repeat("A", 43)}, "", r)
			},
			"invented token": func(s *acctServer, r acctRequest) acctReply {
				return s.call(t, nil, "gav_"+strings.Repeat("A", 43), r)
			},
		}
		for _, operation := range operations {
			if operation.is(http.MethodGet, "/health") || operation.is(http.MethodPost, "/sessions") {
				open++
				continue
			}
			request := operation.request("{}")
			for name, send := range credentials {
				reply := send(s, request)
				assert.Equal(t, http.StatusUnauthorized, reply.status, "%s with %s: %s", operation, name, reply.body)
			}
			if !operation.is(http.MethodDelete, "/sessions/current") {
				known := admin.send(t, request)
				assert.NotEqual(t, http.StatusUnauthorized, known.status, "%s with a real session is not refused for the credential: %s", operation, known.body)
			}
		}
		assert.Equal(t, 2, open, "the two that are open were found in the contract")
		assert.Equal(t, http.StatusOK, s.call(t, nil, "", acctRequest{method: http.MethodGet, path: "/health"}).status)
		person := org.member(t, "viewer")
		assert.Equal(t, http.StatusNoContent, person.send(t, acctRequest{method: http.MethodDelete, path: "/sessions/current"}).status)
	})

	t.Run("login-03", func(t *testing.T) {
		closed := org.member(t, "viewer")
		nearly := org.member(t, "viewer")

		closed.wrongPasswords(t, 10)
		nearly.wrongPasswords(t, 9)

		refused := closed.signIn(t, closed.Password)
		assert.Equal(t, http.StatusUnauthorized, refused.status, refused.text())
		assert.Nil(t, refused.session())
		allowed := nearly.signIn(t, nearly.Password)
		assert.Equal(t, http.StatusOK, allowed.status, "after nine the right one still enters")
		assert.NotNil(t, allowed.session())
	})

	t.Run("login-04", func(t *testing.T) {
		closed := org.member(t, "viewer")
		nearly := org.member(t, "viewer")
		change := func(p acctPerson, current string) int {
			return p.status(t, acctRequest{http.MethodPost, "/me/password", fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, current, acctSecond)})
		}

		for i := 0; i < 10; i++ {
			require.Equal(t, http.StatusUnauthorized, change(closed, "not-the-password"))
		}
		for i := 0; i < 9; i++ {
			require.Equal(t, http.StatusUnauthorized, change(nearly, "not-the-password"))
		}

		assert.Equal(t, http.StatusUnauthorized, change(closed, closed.Password), "the right current password is refused")
		assert.Equal(t, http.StatusUnauthorized, closed.enters(t), "signing in with the right one is refused too")
		assert.Equal(t, http.StatusNoContent, change(nearly, nearly.Password), "after nine it is accepted")
		assert.Equal(t, http.StatusOK, org.s.signIn(t, org.slug, nearly.Email, acctSecond).status)
	})

	t.Run("login-05", func(t *testing.T) {
		person := org.member(t, "viewer")
		closed := org.member(t, "viewer")
		closed.closeAccount(t)
		require.Equal(t, http.StatusOK, person.enters(t))
		otherOrg := s.newOrg(t, "other")

		tries := map[string]acctReply{
			"unknown email":        s.signIn(t, org.slug, "nobody@"+org.slug+".test", acctOwn),
			"unknown organization": s.signIn(t, "no-such-organization", person.Email, person.Password),
			"wrong password":       person.signIn(t, "not-the-password"),
			"closed account":       closed.signIn(t, closed.Password),
			"other organization":   s.signIn(t, otherOrg.slug, person.Email, person.Password),
		}

		reference := tries["unknown email"]
		require.Equal(t, http.StatusUnauthorized, reference.status, reference.text())
		for name, reply := range tries {
			assert.Equal(t, reference.status, reply.status, name)
			assert.Equal(t, reference.text(), reply.text(), name)
			assert.Equal(t, reference.header.Get("Content-Type"), reply.header.Get("Content-Type"), name)
			assert.Empty(t, reply.setCookies(), name)
		}
	})

	t.Run("login-06", func(t *testing.T) {
		person := org.member(t, "viewer")
		copied := &http.Cookie{Name: person.Cookie.Name, Value: person.Cookie.Value}
		require.Equal(t, http.StatusOK, s.call(t, copied, "", me).status)

		out := person.send(t, acctRequest{method: http.MethodDelete, path: "/sessions/current"})

		assert.Equal(t, http.StatusNoContent, out.status, out.text())
		assert.Equal(t, http.StatusUnauthorized, s.call(t, copied, "", me).status)
	})

	t.Run("login-08", func(t *testing.T) {
		operations := contractOperations(t)
		temporary := org.invite(t, "admin")
		reply := temporary.signIn(t, temporary.Password)
		require.Equal(t, http.StatusOK, reply.status)
		temporary.Cookie = reply.session()
		allowed := func(o contractOperation) bool {
			return o.is(http.MethodGet, "/health") || o.is(http.MethodPost, "/sessions") || o.is(http.MethodGet, "/me") ||
				o.is(http.MethodPost, "/me/password") || o.is(http.MethodDelete, "/sessions/current")
		}
		bodyOf := func(o contractOperation) string {
			if o.is(http.MethodPost, "/me/tokens") {
				return `{"name":"temporary","scopes":["read"]}`
			}
			return "{}"
		}
		refused := 0

		for _, operation := range operations {
			if allowed(operation) {
				continue
			}
			got := temporary.send(t, operation.request(bodyOf(operation)))
			assert.Equal(t, http.StatusForbidden, got.status, "%s: %s", operation, got.body)
			refused++
		}

		assert.Greater(t, refused, 35)
		assert.Equal(t, http.StatusOK, temporary.status(t, me), "they see who they are")
		other := org.invite(t, "admin")
		otherSession := other.signIn(t, other.Password).session()
		assert.Equal(t, http.StatusNoContent, s.call(t, otherSession, "", acctRequest{method: http.MethodDelete, path: "/sessions/current"}).status, "and sign out")
		settled := org.settle(t, temporary)
		for _, operation := range operations {
			if allowed(operation) {
				continue
			}
			got := settled.send(t, operation.request(bodyOf(operation)))
			assert.NotEqual(t, http.StatusForbidden, got.status, "with their own password %s is not refused: %s", operation, got.body)
		}
	})

	t.Run("login-31", func(t *testing.T) {
		operations := contractOperations(t)
		other := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort(t)))
		own := s.url
		crossOrigin := map[string]http.Header{
			"Sec-Fetch-Site same-site":  {"Sec-Fetch-Site": {"same-site"}},
			"Sec-Fetch-Site cross-site": {"Sec-Fetch-Site": {"cross-site"}},
			"Origin of another port":    {"Origin": {other}},
			"Origin null":               {"Origin": {"null"}},
		}
		withoutBrowser := map[string]http.Header{
			"no browser headers": {},
			"same-origin":        {"Sec-Fetch-Site": {"same-origin"}, "Origin": {own}},
			"typed address":      {"Sec-Fetch-Site": {"none"}},
			"Origin of the host": {"Origin": {own}},
		}
		refusal := s.call(t, nil, "", me)
		require.Equal(t, http.StatusUnauthorized, refusal.status)
		var changing []contractOperation
		for _, operation := range operations {
			if operation.method != http.MethodGet {
				changing = append(changing, operation)
			}
		}
		require.Greater(t, len(changing), 20, "the operations that change something were found in the contract")

		for _, operation := range changing {
			person := org.member(t, "admin")
			for name, headers := range crossOrigin {
				reply := s.callWith(t, person.Cookie, "", headers, operation.request("{}"))
				assert.Equal(t, http.StatusForbidden, reply.status, "%s with %s: %s", operation, name, reply.body)
				assert.Equal(t, refusal.header.Get("Content-Type"), reply.header.Get("Content-Type"), "%s with %s", operation, name)
				assert.Contains(t, reply.text(), "another origin", "%s with %s", operation, name)
			}
			for name, headers := range withoutBrowser {
				reply := s.callWith(t, person.Cookie, "", headers, operation.request("{}"))
				assert.NotEqual(t, http.StatusForbidden, reply.status, "%s with %s: %s", operation, name, reply.body)
			}
		}

		person := org.member(t, "viewer")
		reply := s.callWith(t, person.Cookie, "", http.Header{"Sec-Fetch-Site": {"cross-site"}}, me)
		assert.Equal(t, http.StatusOK, reply.status, "reading from a link of another site still works: %s", reply.body)
		bearer := admin.send(t, acctRequest{http.MethodPost, "/me/tokens", `{"name":"scripts","scopes":["admin"]}`})
		require.Equal(t, http.StatusCreated, bearer.status, bearer.text())
		viaToken := s.callWith(t, nil, bearer.str(t, "token"), http.Header{}, acctRequest{http.MethodPost, "/me/tokens", `{"name":"again","scopes":["admin"]}`})
		assert.Equal(t, http.StatusCreated, viaToken.status, "a script with a token and no browser headers works: %s", viaToken.body)

		before, _ := org.people(t, "")
		forged := s.callWith(t, admin.Cookie, "", http.Header{"Sec-Fetch-Site": {"same-site"}, "Origin": {other}}, acctRequest{http.MethodPost, "/admin/users",
			fmt.Sprintf(`{"email":"forged@%s.test","display_name":"forged","password":%q,"role":"admin"}`, org.slug, acctOwn)})
		assert.Equal(t, http.StatusForbidden, forged.status, forged.text())
		afterForged, _ := org.people(t, "")
		assert.Equal(t, before, afterForged, "nobody was created")
		same := s.callWith(t, admin.Cookie, "", http.Header{"Sec-Fetch-Site": {"same-origin"}}, acctRequest{http.MethodPost, "/admin/users",
			fmt.Sprintf(`{"email":"made@%s.test","display_name":"made","password":%q,"role":"viewer"}`, org.slug, acctOwn)})
		assert.Equal(t, http.StatusCreated, same.status, same.text())
		afterSame, _ := org.people(t, "")
		assert.Equal(t, before+1, afterSame)
	})

	t.Run("login-09", func(t *testing.T) {
		person := org.member(t, "viewer")
		change := func(body string) int {
			return person.status(t, acctRequest{http.MethodPost, "/me/password", body})
		}

		assert.Equal(t, http.StatusUnauthorized, change(fmt.Sprintf(`{"current_password":"not-the-password","new_password":%q}`, acctSecond)))
		assert.Equal(t, http.StatusBadRequest, change(fmt.Sprintf(`{"new_password":%q}`, acctSecond)))
		assert.Equal(t, http.StatusBadRequest, change(fmt.Sprintf(`{"current_password":"","new_password":%q}`, acctSecond)))

		assert.Equal(t, http.StatusOK, person.enters(t), "the old password still signs in")
		assert.Equal(t, http.StatusUnauthorized, org.s.signIn(t, org.slug, person.Email, acctSecond).status, "the new one does not")
		assert.Equal(t, http.StatusNoContent, change(fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, person.Password, acctSecond)), "with the current one it changes")
	})

	t.Run("login-10", func(t *testing.T) {
		person := org.member(t, "viewer")
		require.Equal(t, http.StatusOK, person.enters(t))

		person.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/me/password", fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, person.Password, acctSecond)})

		assert.Equal(t, http.StatusUnauthorized, person.enters(t), "the old one")
		assert.Equal(t, http.StatusOK, org.s.signIn(t, org.slug, person.Email, acctSecond).status, "the new one")
	})

	t.Run("login-11", func(t *testing.T) {
		person := org.member(t, "viewer")
		bystander := org.member(t, "viewer")
		browser := person.signIn(t, person.Password).session()
		require.Equal(t, http.StatusOK, s.call(t, browser, "", me).status)
		require.Equal(t, http.StatusOK, person.status(t, me))

		person.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/me/password", fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, person.Password, acctSecond)})

		assert.Equal(t, http.StatusUnauthorized, person.status(t, me), "the one that asked")
		assert.Equal(t, http.StatusUnauthorized, s.call(t, browser, "", me).status, "the other browser")
		assert.Equal(t, http.StatusOK, bystander.status(t, me), "the sessions of other people stay")
	})

	t.Run("login-12", func(t *testing.T) {
		person := org.member(t, "viewer")
		bystander := org.member(t, "viewer")
		require.Equal(t, http.StatusOK, person.status(t, me))

		admin.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/admin/users/" + person.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctTemporary)})

		assert.Equal(t, http.StatusUnauthorized, person.status(t, me))
		assert.Equal(t, http.StatusOK, bystander.status(t, me))
		assert.Equal(t, http.StatusOK, org.s.signIn(t, org.slug, person.Email, acctTemporary).status, "the temporary password enters")
	})

	t.Run("login-13", func(t *testing.T) {
		viaAPI := org.member(t, "viewer")
		viaOperator := org.member(t, "viewer")
		require.Equal(t, false, viaAPI.me(t)["must_change_password"], "before, nobody asked for a change")

		admin.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/admin/users/" + viaAPI.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctTemporary)})
		out, code := s.operator(t, "user", "set-password", "--tenant", org.slug, "--email", viaOperator.Email, "--password", acctTemporary)
		require.Zero(t, code, out)

		first := org.s.signIn(t, org.slug, viaAPI.Email, acctTemporary)
		second := org.s.signIn(t, org.slug, viaOperator.Email, acctTemporary)
		require.Equal(t, http.StatusOK, first.status, first.text())
		require.Equal(t, http.StatusOK, second.status, second.text())
		assert.Equal(t, true, first.fields(t)["must_change_password"])
		assert.Equal(t, true, second.fields(t)["must_change_password"])
	})

	t.Run("login-14", func(t *testing.T) {
		person := org.member(t, "viewer")
		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + person.ID, `{"is_active":false}`})

		admin.send(t, acctRequest{http.MethodPost, "/admin/users/" + person.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctTemporary)})
		viaAPI := org.s.signIn(t, org.slug, person.Email, acctTemporary)
		out, code := s.operator(t, "user", "set-password", "--tenant", org.slug, "--email", person.Email, "--password", acctSecond)
		viaOperator := org.s.signIn(t, org.slug, person.Email, acctSecond)

		assert.Equal(t, http.StatusUnauthorized, viaAPI.status, viaAPI.text())
		assert.Equal(t, http.StatusUnauthorized, viaOperator.status, "exit %d: %s", code, out)
		assert.False(t, org.listed(t, person.ID).IsActive, "the list still says so")
		admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + person.ID, `{"is_active":true}`})
		assert.Equal(t, http.StatusOK, org.s.signIn(t, org.slug, person.Email, acctSecond).status, "the password was really given: only the deactivation kept them out")
	})

	t.Run("login-15", func(t *testing.T) {
		first := org.member(t, "viewer")
		second := org.member(t, "viewer")
		require.Equal(t, first.Password, second.Password)
		hashOf := func(p acctPerson) string {
			return s.scalar(t, "SELECT c.password_hash FROM authentication_password_credentials c JOIN iam_users u ON u.id = c.user_id WHERE u.id = $1", p.ID)
		}

		a, b := hashOf(first), hashOf(second)

		assert.True(t, strings.HasPrefix(a, "$argon2id$"), a)
		assert.True(t, strings.HasPrefix(b, "$argon2id$"), b)
		assert.NotEqual(t, a, b, "the same password gives two different stored values")
		for _, plain := range []string{acctOwn, acctTemporary} {
			assert.NotContains(t, a, plain)
		}
		rows, err := s.db.QueryContext(context.Background(), "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'")
		require.NoError(t, err)
		var tables []string
		for rows.Next() {
			var name string
			require.NoError(t, rows.Scan(&name))
			tables = append(tables, name)
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		require.Greater(t, len(tables), 5)
		for _, table := range tables {
			for _, plain := range []string{acctOwn, acctTemporary, acctSecond} {
				found := s.scalar(t, fmt.Sprintf(`SELECT count(*)::text FROM %q x WHERE x::text LIKE '%%' || $1 || '%%'`, table), plain)
				assert.Equal(t, "0", found, "%s holds the password in plain text", table)
			}
		}
		assert.Equal(t, "1", s.scalar(t, `SELECT count(*)::text FROM iam_users x WHERE x::text LIKE '%' || $1 || '%'`, first.Email), "the same search does find what is stored")
		assert.NotContains(t, s.log.String(), acctOwn)
		assert.NotContains(t, s.log.String(), acctTemporary)
	})

	t.Run("login-16", func(t *testing.T) {
		person := org.member(t, "viewer")
		email := fmt.Sprintf("answers@%s.test", org.slug)
		signedIn := person.signIn(t, person.Password)
		added := admin.expect(t, http.StatusCreated, acctRequest{http.MethodPost, "/admin/users", fmt.Sprintf(`{"email":%q,"display_name":"Answers","password":%q,"role":"viewer"}`, email, acctTemporary)})
		changed := admin.expect(t, http.StatusOK, acctRequest{http.MethodPatch, "/admin/users/" + added.str(t, "id"), `{"role":"maintainer"}`})
		answers := map[string]acctReply{
			"POST /sessions":    signedIn,
			"GET /me":           person.expect(t, http.StatusOK, me),
			"POST /admin/users": added,
			"GET /admin/users":  admin.expect(t, http.StatusOK, acctRequest{method: http.MethodGet, path: "/admin/users"}),
			"PATCH":             changed,
		}
		storedHash := s.scalar(t, "SELECT c.password_hash FROM authentication_password_credentials c WHERE c.user_id = $1", person.ID)
		require.NotEmpty(t, storedHash)

		for name, reply := range answers {
			text := strings.ReplaceAll(strings.ToLower(reply.text()), "must_change_password", "")
			assert.NotContains(t, reply.text(), acctOwn, name)
			assert.NotContains(t, reply.text(), acctTemporary, name)
			assert.NotContains(t, reply.text(), storedHash, name)
			assert.NotContains(t, text, "password", name)
			assert.NotContains(t, text, "hash", name)
			assert.NotContains(t, text, "argon", name)
			assert.Contains(t, reply.text(), "@", "%s has people in it", name)
		}
	})

	t.Run("login-20", func(t *testing.T) {
		person := org.member(t, "maintainer")
		colleague := org.member(t, "viewer")

		reply := person.signIn(t, person.Password)

		require.Equal(t, http.StatusOK, reply.status)
		got := reply.fields(t)
		assert.Equal(t, person.Email, got["email"])
		assert.Equal(t, "maintainer", got["role"])
		permissions, ok := got["permissions"].([]any)
		require.True(t, ok, "%s", reply.body)
		assert.NotEmpty(t, permissions)
		tenantID, _ := got["tenant_id"].(string)
		assert.NotEmpty(t, tenantID)
		assert.Equal(t, got, s.call(t, reply.session(), "", me).fields(t), "GET /me says the same")
		assert.Equal(t, tenantID, colleague.me(t)["tenant_id"], "the same organization has the same id")
		assert.NotEqual(t, tenantID, s.newOrg(t, "other").admin.me(t)["tenant_id"])
	})

	t.Run("login-21", func(t *testing.T) {
		person := org.member(t, "viewer")
		person.closeAccount(t)
		moveFailure := func(interval string) {
			s.sql(t, "UPDATE authentication_password_credentials SET last_failure_at = now() - $1::interval WHERE user_id = $2", interval, person.ID)
		}

		moveFailure("14 minutes")
		assert.Equal(t, http.StatusUnauthorized, person.enters(t), "after 14 minutes it is still closed")
		moveFailure("16 minutes")
		reply := person.signIn(t, person.Password)

		assert.Equal(t, http.StatusOK, reply.status, "after 15 minutes the right password enters: %s", reply.body)
		assert.NotNil(t, reply.session())
	})

	t.Run("login-22", func(t *testing.T) {
		person := org.member(t, "viewer")
		for i := 0; i < 20; i++ {
			require.Equal(t, http.StatusOK, person.enters(t), "sign-in %d", i)
		}
		statuses := make([]int, 20)
		var wg sync.WaitGroup
		for i := range statuses {
			wg.Add(1)
			go func() {
				defer wg.Done()
				statuses[i] = person.signIn(t, person.Password).status
			}()
		}
		wg.Wait()
		for i, status := range statuses {
			assert.Equal(t, http.StatusOK, status, "sign-in %d at once", i)
		}
		assert.Equal(t, http.StatusUnauthorized, person.signIn(t, "not-the-password").status, "a wrong one is still refused")
		assert.Equal(t, http.StatusOK, person.enters(t))
	})

	t.Run("login-23", func(t *testing.T) {
		person := org.member(t, "viewer")

		ofDefault := s.signIn(t, "", acctSeedAdmin, acctSeedPass)
		ofOther := s.signIn(t, "", person.Email, person.Password)

		assert.Equal(t, http.StatusOK, ofDefault.status, ofDefault.text())
		assert.Equal(t, http.StatusUnauthorized, ofOther.status, ofOther.text())
		assert.Equal(t, http.StatusOK, person.enters(t), "the same person enters when the organization is named")
		assert.Equal(t, http.StatusOK, s.signIn(t, "default", acctSeedAdmin, acctSeedPass).status)
	})

	t.Run("login-24", func(t *testing.T) {
		for _, tenant := range []string{`""`, `" "`} {
			reply := s.rawSignIn(t, fmt.Sprintf(`{"email":%q,"password":%q,"tenant":%s}`, acctSeedAdmin, acctSeedPass, tenant))
			assert.Equal(t, http.StatusBadRequest, reply.status, "tenant %s: %s", tenant, reply.body)
			assert.Contains(t, reply.text(), "tenant")
			assert.Nil(t, reply.session(), "tenant %s", tenant)
		}
		right := s.rawSignIn(t, fmt.Sprintf(`{"email":%q,"password":%q,"tenant":"default"}`, acctSeedAdmin, acctSeedPass))
		assert.Equal(t, http.StatusOK, right.status, "the same person with the organization written enters")
	})

	t.Run("login-25", func(t *testing.T) {
		other := org.member(t, "viewer")
		own := acctRequest{http.MethodPost, "/admin/users/" + admin.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctSecond)}

		refused := admin.send(t, own)

		assert.Equal(t, http.StatusConflict, refused.status, refused.text())
		assert.Equal(t, http.StatusOK, admin.enters(t), "the password is the same")
		assert.Equal(t, http.StatusUnauthorized, admin.signIn(t, acctSecond).status)
		admin.expect(t, http.StatusNoContent, acctRequest{http.MethodPost, "/admin/users/" + other.ID + "/password", fmt.Sprintf(`{"password":%q}`, acctSecond)})
	})

	t.Run("login-27", func(t *testing.T) {
		person := org.member(t, "viewer")
		bystander := org.member(t, "viewer")
		require.Equal(t, http.StatusOK, person.status(t, me))

		out, code := s.operator(t, "user", "set-password", "--tenant", org.slug, "--email", person.Email, "--password", acctSecond)

		require.Zero(t, code, out)
		assert.Equal(t, http.StatusUnauthorized, person.enters(t), "the old one")
		assert.Equal(t, http.StatusOK, org.s.signIn(t, org.slug, person.Email, acctSecond).status, "the new one")
		assert.Equal(t, http.StatusUnauthorized, person.status(t, me), "the session that was open")
		assert.Equal(t, http.StatusOK, bystander.status(t, me), "other people keep theirs")
	})

	t.Run("login-28", func(t *testing.T) {
		person := org.member(t, "viewer")

		out, code := s.operator(t, "user", "set-password", "--tenant", org.slug, "--email", person.Email)

		require.Zero(t, code, out)
		found := regexp.MustCompile(`password=(\S+)`).FindAllStringSubmatch(out, -1)
		require.Len(t, found, 1, "one line has the password: %s", out)
		generated := strings.Trim(found[0][1], `"`)
		assert.Equal(t, 1, strings.Count(out, generated), "written a single time")
		assert.Equal(t, http.StatusOK, org.s.signIn(t, org.slug, person.Email, generated).status, "it signs in")
		assert.Equal(t, http.StatusUnauthorized, person.enters(t), "the old one does not")
	})

	t.Run("login-29", func(t *testing.T) {
		person := org.member(t, "viewer")
		before := s.passwordHashes(t)
		require.NotEmpty(t, before)

		outUnknownEmail, codeEmail := s.operator(t, "user", "set-password", "--tenant", org.slug, "--email", "nobody@"+org.slug+".test", "--password", acctSecond)
		outUnknownTenant, codeTenant := s.operator(t, "user", "set-password", "--tenant", "no-such-organization", "--email", person.Email, "--password", acctSecond)

		assert.NotZero(t, codeEmail, outUnknownEmail)
		assert.NotZero(t, codeTenant, outUnknownTenant)
		assert.Equal(t, before, s.passwordHashes(t), "nobody's password changed")
		assert.Equal(t, http.StatusOK, person.enters(t))
		out, code := s.operator(t, "user", "set-password", "--tenant", org.slug, "--email", person.Email, "--password", acctSecond)
		assert.Zero(t, code, "the same command for a person that exists works: %s", out)
		assert.NotEqual(t, before, s.passwordHashes(t))
	})
}

func TestServer_LoginPromisesSessionTime(t *testing.T) {
	t.Parallel()
	s := startAcctServer(t, "GAVEL_SESSION_TTL_HOURS=1")
	org := s.newOrg(t, "ttl")
	person := org.member(t, "viewer")
	me := acctRequest{method: http.MethodGet, path: "/me"}

	t.Run("login-07", func(t *testing.T) {
		s.sql(t, "DELETE FROM iam_sessions WHERE user_id = $1", person.ID)
		session := person.signIn(t, person.Password).session()
		require.NotNil(t, session)
		lasting := s.scalar(t, "SELECT round(extract(epoch FROM expires_at - created_at))::text FROM iam_sessions WHERE user_id = $1", person.ID)
		assert.Equal(t, "3600", lasting, "the session is meant to last the hour that was asked")
		require.Equal(t, http.StatusOK, s.call(t, session, "", me).status)
		move := func(minutes int) {
			s.sql(t, "UPDATE iam_sessions SET created_at = created_at - make_interval(mins => $1), expires_at = expires_at - make_interval(mins => $1), password_set_at = password_set_at - make_interval(mins => $1) WHERE user_id = $2", minutes, person.ID)
			s.sql(t, "UPDATE authentication_password_credentials SET changed_at = changed_at - make_interval(mins => $1) WHERE user_id = $2", minutes, person.ID)
			s.sql(t, "UPDATE iam_users SET active_since = active_since - make_interval(mins => $1) WHERE id = $2", minutes, person.ID)
			s.sql(t, "UPDATE iam_tenants SET active_since = active_since - make_interval(mins => $1)", minutes)
		}

		move(59)
		assert.Equal(t, http.StatusOK, s.call(t, session, "", me).status, "59 minutes in, it still works")
		move(2)

		reply := s.call(t, session, "", me)
		assert.Equal(t, http.StatusUnauthorized, reply.status, "61 minutes in, it does not: %s", reply.body)
	})
}

func TestServer_LoginPromisesSecureCookie(t *testing.T) {
	t.Parallel()
	secure := startAcctServer(t, "GAVEL_SECURE_COOKIES=true")
	plain := startAcctServer(t)

	t.Run("login-19", func(t *testing.T) {
		withSecure := secure.signIn(t, "", acctSeedAdmin, acctSeedPass)
		without := plain.signIn(t, "", acctSeedAdmin, acctSeedPass)

		require.Equal(t, http.StatusOK, withSecure.status)
		require.Equal(t, http.StatusOK, without.status)
		require.Len(t, withSecure.setCookies(), 1)
		assert.Contains(t, withSecure.setCookies()[0], "gavel_session=")
		assert.Regexp(t, `(?i);\s*Secure(;|$)`, withSecure.setCookies()[0])
		require.Len(t, without.setCookies(), 1)
		assert.NotRegexp(t, `(?i);\s*Secure(;|$)`, without.setCookies()[0], "without the variable the cookie is not Secure")
	})
}

func TestServer_LoginPromisesDatabaseFailure(t *testing.T) {
	t.Parallel()
	s := startAcctServer(t)
	org := s.newOrg(t, "down")
	person := org.member(t, "viewer")
	person.wrongPasswords(t, 9)
	name := strings.TrimPrefix(mustParseURL(t, s.dsn).Path, "/")
	shared, err := database.Open(context.Background(), testkit.TestDSN(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, shared.Close()) })
	switchConnections := func(allowed bool) {
		_, err := shared.ExecContext(context.Background(), fmt.Sprintf("ALTER DATABASE %s ALLOW_CONNECTIONS %t", name, allowed))
		require.NoError(t, err)
		if !allowed {
			_, err = shared.ExecContext(context.Background(), "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()", name)
			require.NoError(t, err)
		}
	}

	t.Run("login-26", func(t *testing.T) {
		switchConnections(false)
		var wrong, right acctReply
		func() {
			defer switchConnections(true)
			wrong = person.signIn(t, "not-the-password")
			right = person.signIn(t, person.Password)
		}()

		assert.Equal(t, http.StatusInternalServerError, wrong.status, wrong.text())
		assert.Equal(t, http.StatusInternalServerError, right.status, right.text())
		assert.Nil(t, right.session())
		var back acctReply
		require.Eventually(t, func() bool {
			back = person.signIn(t, person.Password)
			return back.status != http.StatusInternalServerError
		}, 30*time.Second, 100*time.Millisecond)
		assert.Equal(t, http.StatusOK, back.status, "nine wrong ones and one that met the failure: the failure did not count for the ten (%s)", back.body)
	})
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	require.NoError(t, err)
	return parsed
}
