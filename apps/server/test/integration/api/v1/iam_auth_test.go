package v1integration

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
)

func TestCreateSession_Success(t *testing.T) {
	f := newTestFixture(t)

	res := f.do(t, http.MethodPost, "/sessions", map[string]string{
		"email":    adminEmail,
		"password": adminPassword,
	}, nil)

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())

	var profile struct {
		ID                 string `json:"id"`
		Email              string `json:"email"`
		Role               string `json:"role"`
		MustChangePassword bool   `json:"must_change_password"`
	}
	mustDecode(t, res.Body.Bytes(), &profile)
	require.Equal(t, adminEmail, profile.Email)
	require.Equal(t, "admin", profile.Role)
	require.False(t, profile.MustChangePassword)

	var found bool
	for _, c := range res.Result().Cookies() {
		if c.Name == sessionCookieName {
			found = true
			require.NotEmpty(t, c.Value)
			require.True(t, c.HttpOnly)
		}
	}
	require.True(t, found, "expected session cookie")
}

func TestCreateSession_InvalidPassword(t *testing.T) {
	f := newTestFixture(t)

	res := f.do(t, http.MethodPost, "/sessions", map[string]string{
		"email":    adminEmail,
		"password": "wrong",
	}, nil)

	require.Equal(t, http.StatusUnauthorized, res.Code)
	require.Contains(t, res.Body.String(), "invalid credentials")
}

func TestCreateSession_MissingBody(t *testing.T) {
	f := newTestFixture(t)

	res := f.do(t, http.MethodPost, "/sessions", map[string]string{}, nil)

	require.Equal(t, http.StatusBadRequest, res.Code)
}

func TestGetMe_Unauthenticated(t *testing.T) {
	f := newTestFixture(t)
	res := f.do(t, http.MethodGet, "/me", nil, nil)
	require.Equal(t, http.StatusUnauthorized, res.Code)
}

func TestGetMe_AfterLogin(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodGet, "/me", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())

	var profile struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	mustDecode(t, res.Body.Bytes(), &profile)
	require.Equal(t, adminEmail, profile.Email)
	require.Equal(t, "admin", profile.Role)
}

func TestDeleteCurrentSession_ClearsCookie(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodDelete, "/sessions/current", nil, cookie)
	require.Equal(t, http.StatusNoContent, res.Code)

	var cleared bool
	for _, c := range res.Result().Cookies() {
		if c.Name == sessionCookieName && c.MaxAge < 0 {
			cleared = true
		}
	}
	require.True(t, cleared, "expected session cookie to be cleared")
}

func TestDeleteCurrentSession_RevokesServerSide(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodGet, "/me", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code)

	res = fixture.do(t, http.MethodDelete, "/sessions/current", nil, cookie)
	require.Equal(t, http.StatusNoContent, res.Code)

	res = fixture.do(t, http.MethodGet, "/me", nil, cookie)
	require.Equal(t, http.StatusUnauthorized, res.Code)
}

func TestChangeMyPassword_Success(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, viewerEmail, viewerPassword)

	res := fixture.do(t, http.MethodPost, "/me/password", map[string]string{
		"current_password": viewerPassword,
		"new_password":     "newSecret!23",
	}, cookie)

	require.Equal(t, http.StatusNoContent, res.Code, res.Body.String())

	loginRes := fixture.do(t, http.MethodPost, "/sessions", map[string]string{
		"email":    viewerEmail,
		"password": "newSecret!23",
	}, nil)
	require.Equal(t, http.StatusOK, loginRes.Code)
}

func TestChangeMyPassword_WrongCurrent(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, viewerEmail, viewerPassword)

	res := f.do(t, http.MethodPost, "/me/password", map[string]string{
		"current_password": "wrong",
		"new_password":     "newSecret!23",
	}, cookie)

	require.Equal(t, http.StatusUnauthorized, res.Code)
}

const scopeAdmin = "admin"

type level int

const (
	open level = iota
	authenticated
	ingest
	projectSync
	pullRequest
	credentials
	administrator
)

var routePermissions = map[string]level{
	"GET /health":                       open,
	"POST /sessions":                    open,
	"DELETE /sessions/current":          authenticated,
	"GET /me":                           authenticated,
	"POST /me/password":                 credentials,
	"GET /me/tokens":                    authenticated,
	"POST /me/tokens":                   credentials,
	"DELETE /me/tokens/{id}":            credentials,
	"GET /gavelspaces":                  authenticated,
	"GET /gavelspaces/{name}":           authenticated,
	"POST /gavelspaces":                 administrator,
	"POST /gavelspaces/{name}/projects": administrator,
	"DELETE /gavelspaces/{name}/projects/{project_id}": administrator,
	"GET /projects":                    authenticated,
	"POST /projects":                   projectSync,
	"GET /projects/{key}":              authenticated,
	"GET /projects/{key}/casefiles":    authenticated,
	"GET /projects/{key}/pleadings":    authenticated,
	"GET /projects/{key}/baseline":     authenticated,
	"GET /projects/{key}/source":       authenticated,
	"POST /projects/{key}/source":      ingest,
	"PUT /projects/{key}/quality-gate": administrator,
	"PUT /projects/{key}/languages":    administrator,
	"POST /projects/{key}/pleadings":   pullRequest,
	"GET /pleadings":                   authenticated,
	"GET /pleadings/{id}":              authenticated,
	"PATCH /pleadings/{id}":            administrator,
	"GET /casefiles":                   authenticated,
	"POST /casefiles":                  ingest,
	"GET /casefiles/{id}":              authenticated,
	"POST /casefiles/{id}/evidence":    ingest,
	"POST /casefiles/{id}/finalize":    ingest,
	"GET /findings":                    authenticated,
	"GET /search":                      authenticated,
	"POST /admin/users":                administrator,
}

type caller struct {
	name    string
	session bool
	token   bool
	role    string
	scope   string
}

func (who caller) canWrite() bool { return who.role == "maintainer" || who.role == scopeAdmin }

func (who caller) anonymous() bool { return !who.session && !who.token }

func (who caller) holds(scope string) bool {
	if !who.token || who.scope != scope {
		return false
	}
	switch scope {
	case "read":
		return true
	case "ingest":
		return who.canWrite()
	}
	return who.role == scopeAdmin
}

func (l level) allows(who caller) bool {
	if l == open {
		return true
	}
	if who.anonymous() {
		return false
	}
	switch l {
	case authenticated:
		return true
	case ingest:
		return (who.session && who.canWrite()) || who.holds("ingest")
	case projectSync:
		return (who.session && who.role == scopeAdmin) || who.holds("project_sync")
	case pullRequest:
		return (who.session && who.role == scopeAdmin) || who.holds("ingest")
	case credentials:
		return who.session || who.holds(scopeAdmin)
	case administrator:
		return who.role == scopeAdmin && (who.session || who.holds(scopeAdmin))
	}
	return false
}

type credential func(*http.Request)

func TestEveryRouteDeclaresItsPermissions(t *testing.T) {
	fixture := newTestFixture(t)
	routes, ok := fixture.mux.(chi.Routes)
	require.True(t, ok, "the mux must be a chi router")

	registered := map[string]bool{}
	require.NoError(t, chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered[method+" "+route] = true
		return nil
	}))

	var undeclared, stale []string
	for key := range registered {
		if _, declared := routePermissions[key]; !declared {
			undeclared = append(undeclared, key)
		}
	}
	for key := range routePermissions {
		if !registered[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(undeclared)
	sort.Strings(stale)

	assert.Empty(t, undeclared, "these routes have no entry in routePermissions (iam_auth_test.go): "+
		"add one line per route with the lowest level that may call it "+
		"(open, authenticated, ingest, projectSync, pullRequest, credentials or administrator); "+
		"the permission table then checks it against every kind of caller")
	assert.Empty(t, stale, "these entries in routePermissions match no route of the mux: remove them")
}

func TestViewersNeverWrite(t *testing.T) {
	exempt := map[string]bool{
		"POST /sessions":           true,
		"DELETE /sessions/current": true,
		"POST /me/password":        true,
		"POST /me/tokens":          true,
		"DELETE /me/tokens/{id}":   true,
	}
	callers := seedCallers(t, newTestFixture(t))

	for key, want := range routePermissions {
		if strings.HasPrefix(key, http.MethodGet+" ") || exempt[key] {
			continue
		}
		for _, who := range callers.list {
			if who.role == "viewer" {
				assert.False(t, want.allows(who),
					"%s is read-only and must not be allowed to write on %s: no route that writes may accept a viewer, except the caller's own credentials and closing the session",
					who.name, key)
			}
		}
	}
}

func TestPermissionTable(t *testing.T) {
	routes, ok := newTestFixture(t).mux.(chi.Routes)
	require.True(t, ok, "the mux must be a chi router")

	var keys []string
	require.NoError(t, chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		keys = append(keys, method+" "+route)
		return nil
	}))
	sort.Strings(keys)

	for _, key := range keys {
		want, declared := routePermissions[key]
		if !declared {
			continue
		}
		t.Run(key, func(t *testing.T) {
			fixture := newTestFixture(t)
			callers := seedCallers(t, fixture)
			method, pattern, _ := strings.Cut(key, " ")
			path := concretePath(pattern)
			for _, who := range callers.list {
				t.Run(who.name, func(t *testing.T) {
					res := fixture.call(method, path, callers.credentials[who.name])
					if want.allows(who) {
						assert.NotContains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, res.Code,
							"%s should be allowed to call %s: %s", who.name, key, res.Body.String())
						return
					}
					refused := http.StatusForbidden
					if who.anonymous() {
						refused = http.StatusUnauthorized
					}
					assert.Equal(t, refused, res.Code,
						"%s should be refused on %s: %s", who.name, key, res.Body.String())
				})
			}
		})
	}
}

var pathParam = regexp.MustCompile(`\{([^}]+)\}`)

func concretePath(pattern string) string {
	return pathParam.ReplaceAllStringFunc(pattern, func(param string) string {
		if strings.Contains(param, "id") {
			return uuid.NewString()
		}
		return "x"
	})
}

func (f *testFixture) call(method, path string, apply credential) *httptest.ResponseRecorder {
	var body *bytes.Reader
	if method == http.MethodGet {
		body = bytes.NewReader(nil)
	} else {
		body = bytes.NewReader([]byte("{}"))
	}
	req := httptest.NewRequestWithContext(context.Background(), method, path, body)
	req.Header.Set("Content-Type", "application/json")
	apply(req)
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

type callerSet struct {
	list        []caller
	credentials map[string]credential
}

func seedCallers(t *testing.T, fixture *testFixture) callerSet {
	t.Helper()
	ctx := context.Background()

	slug, err := tenantvo.NewSlug(defaultTenantSlug)
	require.NoError(t, err)
	home, err := fixture.tenants.BySlug(ctx, slug)
	require.NoError(t, err)
	seedUser(t, ctx, fixture.users, fixture.hasher, home, "maintainer@example.com", "Maintainer", uservo.RoleMaintainer, "maintainerpw!")
	former := seedUser(t, ctx, fixture.users, fixture.hasher, home, "former@example.com", "Former", uservo.RoleAdmin, "formerpw!!")
	lowered := seedUser(t, ctx, fixture.users, fixture.hasher, home, "lowered@example.com", "Lowered", uservo.RoleAdmin, "loweredpw!")

	set := callerSet{credentials: map[string]credential{}}
	add := func(who caller, apply credential) {
		set.list = append(set.list, who)
		set.credentials[who.name] = apply
	}
	asCookie := func(cookie *http.Cookie) credential {
		return func(req *http.Request) { req.AddCookie(cookie) }
	}
	asBearer := func(secret string) credential {
		return func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+secret) }
	}

	adminCookie := fixture.loginCookie(t, adminEmail, adminPassword)
	viewerCookie := fixture.loginCookie(t, viewerEmail, viewerPassword)
	maintainerCookie := fixture.loginCookie(t, "maintainer@example.com", "maintainerpw!")
	formerCookie := fixture.loginCookie(t, "former@example.com", "formerpw!!")
	loweredCookie := fixture.loginCookie(t, "lowered@example.com", "loweredpw!")

	add(caller{name: "nobody"}, func(*http.Request) {})
	add(caller{name: "viewer session", session: true, role: "viewer"}, asCookie(viewerCookie))
	add(caller{name: "maintainer session", session: true, role: "maintainer"}, asCookie(maintainerCookie))
	add(caller{name: "administrator session", session: true, role: scopeAdmin}, asCookie(adminCookie))

	for _, scope := range []string{"ingest", "read", "project_sync", scopeAdmin} {
		add(caller{name: "administrator token " + scope, token: true, role: scopeAdmin, scope: scope},
			asBearer(fixture.issueToken(t, adminCookie, scope)))
	}
	add(caller{name: "maintainer token ingest", token: true, role: "maintainer", scope: "ingest"},
		asBearer(fixture.issueToken(t, maintainerCookie, "ingest")))
	add(caller{name: "viewer token read", token: true, role: "viewer", scope: "read"},
		asBearer(fixture.issueToken(t, viewerCookie, "read")))

	demotedSecret := fixture.issueToken(t, formerCookie, scopeAdmin)
	demotedIngest := fixture.issueToken(t, formerCookie, "ingest")
	demotedSync := fixture.issueToken(t, formerCookie, "project_sync")
	demoted, err := user.ReconstituteUser(former.ID(), former.TenantID(), former.Email(), former.DisplayName(),
		uservo.RoleViewer, former.PasswordHash(), false, true, former.CreatedAt(), former.LastLoginAt())
	require.NoError(t, err)
	require.NoError(t, fixture.users.Save(ctx, demoted))
	add(caller{name: "demoted administrator token admin", token: true, role: "viewer", scope: scopeAdmin}, asBearer(demotedSecret))
	add(caller{name: "demoted administrator token ingest", token: true, role: "viewer", scope: "ingest"}, asBearer(demotedIngest))
	add(caller{name: "demoted administrator token project_sync", token: true, role: "viewer", scope: "project_sync"}, asBearer(demotedSync))

	loweredSync := fixture.issueToken(t, loweredCookie, "project_sync")
	loweredAdmin := fixture.issueToken(t, loweredCookie, scopeAdmin)
	maintainer, err := user.ReconstituteUser(lowered.ID(), lowered.TenantID(), lowered.Email(), lowered.DisplayName(),
		uservo.RoleMaintainer, lowered.PasswordHash(), false, true, lowered.CreatedAt(), lowered.LastLoginAt())
	require.NoError(t, err)
	require.NoError(t, fixture.users.Save(ctx, maintainer))
	add(caller{name: "demoted to maintainer token project_sync", token: true, role: "maintainer", scope: "project_sync"}, asBearer(loweredSync))
	add(caller{name: "demoted to maintainer token admin", token: true, role: "maintainer", scope: scopeAdmin}, asBearer(loweredAdmin))

	return set
}

func (f *testFixture) issueToken(t *testing.T, cookie *http.Cookie, scope string) string {
	t.Helper()
	res := f.do(t, http.MethodPost, "/me/tokens", map[string]any{"name": "t-" + scope, "scopes": []string{scope}}, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
	var body struct {
		Token string `json:"token"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.NotEmpty(t, body.Token)
	return body.Token
}
