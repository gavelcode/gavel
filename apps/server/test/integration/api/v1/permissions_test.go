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

type level int

const (
	open level = iota
	authenticated
	ingest
	projectSync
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
	"POST /projects/{key}/pleadings":   administrator,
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

func (c caller) anonymous() bool { return !c.session && !c.token }

func (l level) allows(c caller) bool {
	if l == open {
		return true
	}
	if c.anonymous() {
		return false
	}
	switch l {
	case authenticated:
		return true
	case ingest:
		return c.session || c.scope == "ingest"
	case projectSync:
		return (c.session && c.role == "admin") || c.scope == "project_sync"
	case credentials:
		return c.session || c.scope == "admin"
	case administrator:
		return c.role == "admin" && (c.session || c.scope == "admin")
	}
	return false
}

type credential func(*http.Request)

func TestEveryRouteDeclaresItsPermissions(t *testing.T) {
	f := newTestFixture(t)
	routes, ok := f.mux.(chi.Routes)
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

	assert.Empty(t, undeclared, "these routes have no entry in routePermissions (permissions_test.go): "+
		"add one line per route with the lowest level that may call it "+
		"(open, authenticated, ingest, projectSync, credentials or administrator); "+
		"the permission table then checks it against every kind of caller")
	assert.Empty(t, stale, "these entries in routePermissions match no route of the mux: remove them")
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
			f := newTestFixture(t)
			callers := seedCallers(t, f)
			method, pattern, _ := strings.Cut(key, " ")
			path := concretePath(pattern)
			for _, c := range callers.list {
				t.Run(c.name, func(t *testing.T) {
					res := f.call(method, path, callers.credentials[c.name])
					if want.allows(c) {
						assert.NotContains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, res.Code,
							"%s should be allowed to call %s: %s", c.name, key, res.Body.String())
						return
					}
					refused := http.StatusForbidden
					if c.anonymous() {
						refused = http.StatusUnauthorized
					}
					assert.Equal(t, refused, res.Code,
						"%s should be refused on %s: %s", c.name, key, res.Body.String())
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
	req := httptest.NewRequest(method, path, body)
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

func seedCallers(t *testing.T, f *testFixture) callerSet {
	t.Helper()
	ctx := context.Background()

	slug, err := tenantvo.NewSlug(defaultTenantSlug)
	require.NoError(t, err)
	home, err := f.tenants.BySlug(ctx, slug)
	require.NoError(t, err)
	seedUser(t, ctx, f.users, f.hasher, home, "maintainer@example.com", "Maintainer", uservo.RoleMaintainer, "maintainerpw!")
	former := seedUser(t, ctx, f.users, f.hasher, home, "former@example.com", "Former", uservo.RoleAdmin, "formerpw!!")

	set := callerSet{credentials: map[string]credential{}}
	add := func(c caller, apply credential) {
		set.list = append(set.list, c)
		set.credentials[c.name] = apply
	}
	asCookie := func(cookie *http.Cookie) credential {
		return func(req *http.Request) { req.AddCookie(cookie) }
	}
	asBearer := func(secret string) credential {
		return func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+secret) }
	}

	adminCookie := f.loginCookie(t, adminEmail, adminPassword)
	viewerCookie := f.loginCookie(t, viewerEmail, viewerPassword)
	maintainerCookie := f.loginCookie(t, "maintainer@example.com", "maintainerpw!")
	formerCookie := f.loginCookie(t, "former@example.com", "formerpw!!")

	add(caller{name: "nobody"}, func(*http.Request) {})
	add(caller{name: "viewer session", session: true, role: "viewer"}, asCookie(viewerCookie))
	add(caller{name: "maintainer session", session: true, role: "maintainer"}, asCookie(maintainerCookie))
	add(caller{name: "administrator session", session: true, role: "admin"}, asCookie(adminCookie))

	for _, scope := range []string{"ingest", "read", "project_sync", "admin"} {
		add(caller{name: "administrator token " + scope, token: true, role: "admin", scope: scope},
			asBearer(f.issueToken(t, adminCookie, scope)))
	}
	add(caller{name: "viewer token ingest", token: true, role: "viewer", scope: "ingest"},
		asBearer(f.issueToken(t, viewerCookie, "ingest")))

	demotedSecret := f.issueToken(t, formerCookie, "admin")
	demoted, err := user.ReconstituteUser(former.ID(), former.TenantID(), former.Email(), former.DisplayName(),
		uservo.RoleViewer, former.PasswordHash(), false, true, former.CreatedAt(), former.LastLoginAt())
	require.NoError(t, err)
	require.NoError(t, f.users.Save(ctx, demoted))
	add(caller{name: "demoted administrator token admin", token: true, role: "viewer", scope: "admin"}, asBearer(demotedSecret))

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
