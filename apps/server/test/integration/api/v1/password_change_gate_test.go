package v1integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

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
	member := seedUser(ctx, t, fixture.users, fixture.credentials, fixture.hasher, home, "temporary@example.com", "Temporary", uservo.RoleAdmin, "temporarypw!")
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
					if routesOpenToWhoMustChangeThePassword[key] {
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
	seedUser(ctx, t, fixture.users, fixture.credentials, fixture.hasher, home, "must@example.com", "Must", uservo.RoleAdmin, "temporarypw!")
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
	member := seedUser(ctx, t, fixture.users, fixture.credentials, fixture.hasher, home, "flow@example.com", "Flow", uservo.RoleAdmin, "temporarypw!")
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

	changed := callMounted(t, fixture.router, http.MethodPost, "/me/password", map[string]string{"current_password": "replacedpw!", "new_password": "brandnewpw1!"}, asCookie(cookie))
	require.Less(t, changed.Code, 300, changed.Body.String())
	assert.Equal(t, http.StatusUnauthorized, callMounted(t, fixture.router, http.MethodGet, "/me", nil, asCookie(cookie)).Code, "the old session is refused")

	fresh, res := login("brandnewpw1!")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.Equal(t, http.StatusOK, callMounted(t, fixture.router, http.MethodGet, "/projects", nil, asCookie(fresh)).Code)
	assert.Equal(t, http.StatusNoContent, callMounted(t, fixture.router, http.MethodDelete, "/sessions/current", nil, asCookie(fresh)).Code)
}
