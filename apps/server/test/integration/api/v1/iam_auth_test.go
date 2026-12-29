package v1integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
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
	reader
	readerOrSubmitter
	ingest
	projectSync
	pullRequest
	credentials
	sessionOnly
	administrator
)

var routePermissions = map[string]level{
	"GET /health":                                      open,
	"POST /sessions":                                   open,
	"DELETE /sessions/current":                         sessionOnly,
	"GET /me":                                          authenticated,
	"POST /me/password":                                credentials,
	"GET /me/tokens":                                   reader,
	"POST /me/tokens":                                  credentials,
	"DELETE /me/tokens/{id}":                           credentials,
	"GET /gavelspaces":                                 reader,
	"GET /gavelspaces/{name}":                          reader,
	"POST /gavelspaces":                                administrator,
	"DELETE /gavelspaces/{name}":                       administrator,
	"POST /gavelspaces/{name}/declaration":             projectSync,
	"POST /gavelspaces/{name}/projects":                administrator,
	"DELETE /gavelspaces/{name}/projects/{project_id}": administrator,
	"GET /projects":                                    reader,
	"POST /projects":                                   projectSync,
	"GET /projects/{key}":                              readerOrSubmitter,
	"GET /projects/{key}/casefiles":                    reader,
	"GET /projects/{key}/pleadings":                    reader,
	"GET /projects/{key}/baseline":                     readerOrSubmitter,
	"PUT /projects/{key}/quality-gate":                 administrator,
	"POST /projects/{key}/quality-gate":                projectSync,
	"PUT /projects/{key}/default-branch":               administrator,
	"PUT /projects/{key}/languages":                    administrator,
	"POST /projects/{key}/pleadings":                   pullRequest,
	"GET /pleadings":                                   reader,
	"GET /pleadings/{id}":                              reader,
	"GET /casefiles":                                   reader,
	"POST /casefiles":                                  ingest,
	"GET /casefiles/{id}":                              reader,
	"GET /casefiles/{id}/source":                       reader,
	"POST /casefiles/{id}/source":                      ingest,
	"POST /casefiles/{id}/evidence":                    ingest,
	"POST /casefiles/{id}/finalize":                    ingest,
	"GET /findings":                                    reader,
	"GET /findings/history":                            reader,
	"GET /search":                                      reader,
	"POST /admin/users":                                administrator,
	"GET /admin/users":                                 administrator,
	"PATCH /admin/users/{id}":                          administrator,
	"POST /admin/users/{id}/password":                  administrator,
	"GET /admin/users/{id}/tokens":                     administrator,
	"DELETE /admin/users/{id}/tokens":                  administrator,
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
	case reader:
		return who.session || who.holds("read") || who.holds(scopeAdmin)
	case readerOrSubmitter:
		return who.session || who.holds("read") || who.holds(scopeAdmin) || who.holds("ingest")
	case ingest:
		return (who.session && who.canWrite()) || who.holds("ingest")
	case projectSync:
		return (who.session && who.role == scopeAdmin) || who.holds("project_sync")
	case pullRequest:
		return (who.session && who.canWrite()) || who.holds("ingest")
	case credentials:
		return who.session || who.holds(scopeAdmin)
	case sessionOnly:
		return who.session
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
		"(open, authenticated, reader, readerOrSubmitter, ingest, projectSync, pullRequest, credentials, sessionOnly or administrator); "+
		"the permission table then checks it against every kind of caller")
	assert.Empty(t, stale, "these entries in routePermissions match no route of the mux: remove them")
}

func TestOnlyAReadingTokenReads(t *testing.T) {
	submits := map[string]bool{
		"GET /projects/{key}":          true,
		"GET /projects/{key}/baseline": true,
	}
	fixture := newTestFixture(t)
	callers := seedCallers(t, fixture)

	for key := range routePermissions {
		if !strings.HasPrefix(key, http.MethodGet+" ") || key == "GET /health" || key == "GET /me" {
			continue
		}
		_, pattern, _ := strings.Cut(key, " ")
		for _, who := range callers.list {
			if !who.token || who.holds("read") || who.holds(scopeAdmin) || (submits[key] && who.holds("ingest")) {
				continue
			}
			res := fixture.call(http.MethodGet, concretePath(pattern), callers.credentials[who.name])
			assert.Equal(t, http.StatusForbidden, res.Code,
				"%s holds neither read nor admin and must not read on %s: only GET /me, GET /health and, for a token that submits runs, the project and its baseline do not need the read scope",
				who.name, key)
		}
	}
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

func TestARefusedTokenSaysWhichScopeItNeeds(t *testing.T) {
	fixture := newTestFixture(t)
	callers := seedCallers(t, fixture)
	tests := []struct {
		caller string
		method string
		path   string
		want   string
	}{
		{caller: "administrator token admin", method: http.MethodPost, path: "/casefiles", want: "this token may not submit results: it needs the ingest scope"},
		{caller: "administrator token read", method: http.MethodPost, path: "/admin/users", want: "this token may not manage people: it needs the admin scope"},
		{caller: "administrator token ingest", method: http.MethodGet, path: "/projects", want: "this token may not view results: it needs the read or admin scope"},
		{caller: "viewer session", method: http.MethodPost, path: "/casefiles", want: "you may not submit results"},
	}
	for _, tcase := range tests {
		t.Run(tcase.caller+" "+tcase.method+" "+tcase.path, func(t *testing.T) {
			res := fixture.call(tcase.method, tcase.path, callers.credentials[tcase.caller])

			require.Equal(t, http.StatusForbidden, res.Code, res.Body.String())
			assert.Contains(t, res.Body.String(), tcase.want)
		})
	}
}

func TestARefusalSaysWhichPermissionIsMissing(t *testing.T) {
	fixture := newTestFixture(t)
	callers := seedCallers(t, fixture)
	tests := []struct {
		caller string
		method string
		path   string
		words  string
	}{
		{caller: "viewer session", method: http.MethodPost, path: "/admin/users", words: "manage people"},
		{caller: "viewer session", method: http.MethodPost, path: "/casefiles", words: "submit results"},
		{caller: "maintainer session", method: http.MethodPost, path: "/projects", words: "keep projects in step with their configuration"},
		{caller: "maintainer session", method: http.MethodPost, path: "/gavelspaces", words: "administer projects and gavelspaces"},
	}
	for _, tcase := range tests {
		t.Run(tcase.caller+" "+tcase.method+" "+tcase.path, func(t *testing.T) {
			res := fixture.call(tcase.method, tcase.path, callers.credentials[tcase.caller])

			require.Equal(t, http.StatusForbidden, res.Code, res.Body.String())
			assert.Contains(t, res.Body.String(), "you may not "+tcase.words)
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
	seedUser(t, fixture.users, fixture.credentials, fixture.hasher, home, "maintainer@example.com", "Maintainer", uservo.RoleMaintainer, "maintainerpw!")
	former := seedUser(t, fixture.users, fixture.credentials, fixture.hasher, home, "former@example.com", "Former", uservo.RoleAdmin, "formerpw!!")
	lowered := seedUser(t, fixture.users, fixture.credentials, fixture.hasher, home, "lowered@example.com", "Lowered", uservo.RoleAdmin, "loweredpw!")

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
	storedFormer, err := fixture.users.ByID(ctx, former.ID())
	require.NoError(t, err)
	demoted, err := user.ReconstituteUser(former.ID(), former.TenantID(), former.Email(), former.DisplayName(),
		uservo.RoleViewer, true, false, former.CreatedAt(), former.ActiveSince(), storedFormer.Version())
	require.NoError(t, err)
	require.NoError(t, fixture.users.Save(ctx, demoted))
	add(caller{name: "demoted administrator token admin", token: true, role: "viewer", scope: scopeAdmin}, asBearer(demotedSecret))
	add(caller{name: "demoted administrator token ingest", token: true, role: "viewer", scope: "ingest"}, asBearer(demotedIngest))
	add(caller{name: "demoted administrator token project_sync", token: true, role: "viewer", scope: "project_sync"}, asBearer(demotedSync))

	loweredSync := fixture.issueToken(t, loweredCookie, "project_sync")
	loweredAdmin := fixture.issueToken(t, loweredCookie, scopeAdmin)
	storedLowered, err := fixture.users.ByID(ctx, lowered.ID())
	require.NoError(t, err)
	maintainer, err := user.ReconstituteUser(lowered.ID(), lowered.TenantID(), lowered.Email(), lowered.DisplayName(),
		uservo.RoleMaintainer, true, false, lowered.CreatedAt(), lowered.ActiveSince(), storedLowered.Version())
	require.NoError(t, err)
	require.NoError(t, fixture.users.Save(ctx, maintainer))
	add(caller{name: "demoted to maintainer token project_sync", token: true, role: "maintainer", scope: "project_sync"}, asBearer(loweredSync))
	add(caller{name: "demoted to maintainer token admin", token: true, role: "maintainer", scope: scopeAdmin}, asBearer(loweredAdmin))

	return set
}

const mustChangeTitle = "the password must be changed before anything else"

const mountedAt = "/api/v1"

var routesOpenToWhoMustChangeThePassword = map[string]bool{
	"GET /me":                  true,
	"POST /me/password":        true,
	"DELETE /sessions/current": true,
}

func callMounted(t *testing.T, router http.Handler, method, path string, body any, apply credential) *httptest.ResponseRecorder {
	t.Helper()
	payload := []byte("{}")
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		require.NoError(t, err)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, mountedAt+path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	apply(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func mountedRouteKeys(t *testing.T, router http.Handler) []string {
	t.Helper()
	routes, ok := router.(chi.Routes)
	require.True(t, ok, "the router must be a chi router")
	var keys []string
	require.NoError(t, chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(route, mountedAt+"/") {
			keys = append(keys, method+" "+strings.TrimPrefix(route, mountedAt))
		}
		return nil
	}))
	sort.Strings(keys)
	return keys
}

func TestWhoMustChangeThePasswordIsRefusedOnEveryRouteButThreeWithASessionAndWithAToken(t *testing.T) {
	fixture := newTestFixture(t)
	ctx := context.Background()
	slug, err := tenantvo.NewSlug(defaultTenantSlug)
	require.NoError(t, err)
	home, err := fixture.tenants.BySlug(ctx, slug)
	require.NoError(t, err)
	member := seedUser(t, fixture.users, fixture.credentials, fixture.hasher, home, "temporary@example.com", "Temporary", uservo.RoleAdmin, "temporarypw!")
	settledCookie := fixture.loginCookie(t, "temporary@example.com", "temporarypw!")
	secret := fixture.issueToken(t, settledCookie, "admin", "read", "ingest", "project_sync")

	stored, err := fixture.credentials.ByUserID(ctx, member.ID())
	require.NoError(t, err)
	hash, err := fixture.hasher.Hash(context.Background(), authenticationtest.Password(t, "replacedpw!"))
	require.NoError(t, err)
	require.NoError(t, stored.ReplaceWithTemporary(hash, testNow))
	stored.ClearEvents()
	require.NoError(t, fixture.credentials.Save(ctx, stored))

	keys := mountedRouteKeys(t, fixture.router)

	callers := map[string]credential{
		"session": func(req *http.Request) { req.AddCookie(fixture.loginCookie(t, "temporary@example.com", "replacedpw!")) },
		"token":   func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+secret) },
	}
	for _, key := range keys {
		want, declared := routePermissions[key]
		require.True(t, declared, "%s has no entry in routePermissions: add it so the password rule is checked on it too", key)
		method, pattern, _ := strings.Cut(key, " ")
		for name, apply := range callers {
			t.Run(key+" "+name, func(t *testing.T) {
				res := callMounted(t, fixture.router, method, concretePath(pattern), nil, apply)
				if want == open || routesOpenToWhoMustChangeThePassword[key] {
					assert.NotContains(t, res.Body.String(), mustChangeTitle, key)
					if want == sessionOnly && name == "token" {
						assert.Equal(t, http.StatusForbidden, res.Code, "%s: %s", key, res.Body.String())
					} else if routesOpenToWhoMustChangeThePassword[key] {
						assert.NotContains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, res.Code, "%s: %s", key, res.Body.String())
					}
					return
				}
				assert.Equal(t, http.StatusForbidden, res.Code, "%s: %s", key, res.Body.String())
				assert.Contains(t, res.Body.String(), mustChangeTitle, key)
			})
		}
	}
}

func TestWhoMustChangeThePasswordCannotCreateATokenThroughTheAPI(t *testing.T) {
	fixture := newTestFixture(t)
	ctx := context.Background()
	slug, err := tenantvo.NewSlug(defaultTenantSlug)
	require.NoError(t, err)
	home, err := fixture.tenants.BySlug(ctx, slug)
	require.NoError(t, err)
	seedUser(t, fixture.users, fixture.credentials, fixture.hasher, home, "must@example.com", "Must", uservo.RoleAdmin, "temporarypw!")
	member, err := fixture.users.ByEmail(ctx, home.ID(), mustEmail(t, "must@example.com"))
	require.NoError(t, err)
	stored, err := fixture.credentials.ByUserID(ctx, member.ID())
	require.NoError(t, err)
	hash, err := fixture.hasher.Hash(context.Background(), authenticationtest.Password(t, "replacedpw!"))
	require.NoError(t, err)
	require.NoError(t, stored.ReplaceWithTemporary(hash, testNow))
	stored.ClearEvents()
	require.NoError(t, fixture.credentials.Save(ctx, stored))
	cookie := fixture.loginCookie(t, "must@example.com", "replacedpw!")

	res := fixture.do(t, http.MethodPost, "/me/tokens", map[string]any{"name": "ci", "scopes": []string{"read"}}, cookie)

	assert.Equal(t, http.StatusForbidden, res.Code)
	assert.Contains(t, res.Body.String(), mustChangeTitle)
}

func mustEmail(t *testing.T, text string) uservo.Email {
	t.Helper()
	email, err := uservo.NewEmail(text)
	require.NoError(t, err)
	return email
}

func TestWhoMustChangeThePasswordCanDoItAndThenWorkNormallyThroughTheMountedServer(t *testing.T) {
	fixture := newTestFixture(t)
	ctx := context.Background()
	slug, err := tenantvo.NewSlug(defaultTenantSlug)
	require.NoError(t, err)
	home, err := fixture.tenants.BySlug(ctx, slug)
	require.NoError(t, err)
	member := seedUser(t, fixture.users, fixture.credentials, fixture.hasher, home, "flow@example.com", "Flow", uservo.RoleAdmin, "temporarypw!")
	stored, err := fixture.credentials.ByUserID(ctx, member.ID())
	require.NoError(t, err)
	hash, err := fixture.hasher.Hash(context.Background(), authenticationtest.Password(t, "replacedpw!"))
	require.NoError(t, err)
	require.NoError(t, stored.ReplaceWithTemporary(hash, testNow))
	stored.ClearEvents()
	require.NoError(t, fixture.credentials.Save(ctx, stored))

	login := func(pw string) (*http.Cookie, *httptest.ResponseRecorder) {
		res := callMounted(t, fixture.router, http.MethodPost, "/sessions", map[string]string{"email": "flow@example.com", "password": pw}, func(*http.Request) {})
		for _, c := range res.Result().Cookies() {
			if c.Name == sessionCookieName {
				return c, res
			}
		}
		return nil, res
	}
	asCookie := func(cookie *http.Cookie) credential { return func(req *http.Request) { req.AddCookie(cookie) } }

	cookie, res := login("replacedpw!")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.Equal(t, http.StatusOK, callMounted(t, fixture.router, http.MethodGet, "/me", nil, asCookie(cookie)).Code)
	refused := callMounted(t, fixture.router, http.MethodGet, "/projects", nil, asCookie(cookie))
	assert.Equal(t, http.StatusForbidden, refused.Code)
	assert.Contains(t, refused.Body.String(), mustChangeTitle)

	fixture.clock.advance(time.Minute)
	changed := callMounted(t, fixture.router, http.MethodPost, "/me/password", map[string]string{"current_password": "replacedpw!", "new_password": "brandnewpw1!"}, asCookie(cookie))
	require.Less(t, changed.Code, 300, changed.Body.String())
	assert.Equal(t, http.StatusUnauthorized, callMounted(t, fixture.router, http.MethodGet, "/me", nil, asCookie(cookie)).Code, "the old session is refused")

	fresh, res := login("brandnewpw1!")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.Equal(t, http.StatusOK, callMounted(t, fixture.router, http.MethodGet, "/projects", nil, asCookie(fresh)).Code)
	assert.Equal(t, http.StatusNoContent, callMounted(t, fixture.router, http.MethodDelete, "/sessions/current", nil, asCookie(fresh)).Code)
}

func declaredStatuses(t *testing.T) map[string]map[string]bool {
	t.Helper()
	rf, err := runfiles.New()
	require.NoError(t, err)
	dir, err := rf.Rlocation("_main/openapi/v1")
	require.NoError(t, err)

	docs := map[string]map[string]any{}
	load := func(name string) map[string]any {
		if doc, ok := docs[name]; ok {
			return doc
		}
		var doc map[string]any
		require.NoError(t, yaml.Unmarshal(readContract(t, filepath.Join(dir, name)), &doc))
		docs[name] = doc
		return doc
	}
	paths, ok := load("openapi.yaml")["paths"].(map[string]any)
	require.True(t, ok)

	out := map[string]map[string]bool{}
	for path, item := range paths {
		resolved := resolvePathItem(t, load, item)
		_, pathParameters := resolved["parameters"].([]any)
		for _, method := range []string{"get", "post", "put", "patch", "delete"} {
			operation, ok := resolved[method].(map[string]any)
			if !ok {
				continue
			}
			statuses := map[string]bool{}
			responses, _ := operation["responses"].(map[string]any)
			for status := range responses {
				statuses[status] = true
			}
			_, ownParameters := operation["parameters"].([]any)
			if pathParameters || ownParameters || operation["requestBody"] != nil {
				statuses["input"] = true
			}
			out[strings.ToUpper(method)+" "+path] = statuses
		}
	}
	return out
}

func statusesOfTheTable(permission level) []string {
	var statuses []string
	if permission != open {
		statuses = append(statuses, "401")
	}
	if permission != open && permission != authenticated {
		statuses = append(statuses, "403")
	}
	return statuses
}

func TestTheContractDeclaresTheRefusalsOfThePermissionTable(t *testing.T) {
	declared := declaredStatuses(t)

	var missing []string
	for route, permission := range routePermissions {
		statuses, found := declared[route]
		if !found {
			missing = append(missing, route+" is not in the contract")
			continue
		}
		for _, status := range statusesOfTheTable(permission) {
			if !statuses[status] {
				missing = append(missing, route+" does not declare "+status)
			}
		}
		if statuses["input"] && !statuses["400"] {
			missing = append(missing, route+" takes input and does not declare 400")
		}
	}
	sort.Strings(missing)

	assert.Empty(t, missing, "the contract declares what the API answers: add these responses to openapi/v1 (%d)", len(missing))
}
