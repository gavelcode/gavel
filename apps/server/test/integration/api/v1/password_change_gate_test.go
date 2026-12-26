package v1integration

import (
	"context"
	"net/http"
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

var routesOpenToWhoMustChangeThePassword = map[string]bool{
	"GET /me":                  true,
	"POST /me/password":        true,
	"DELETE /sessions/current": true,
}

func TestWhoMustChangeThePasswordIsRefusedOnEveryRouteButThreeWithASessionAndWithAToken(t *testing.T) {
	fixture := newTestFixture(t)
	ctx := context.Background()
	slug, err := tenantvo.NewSlug(defaultTenantSlug)
	require.NoError(t, err)
	home, err := fixture.tenants.BySlug(ctx, slug)
	require.NoError(t, err)
	member := seedUser(t, ctx, fixture.users, fixture.credentials, fixture.hasher, home, "temporary@example.com", "Temporary", uservo.RoleAdmin, "temporarypw!")
	settledCookie := fixture.loginCookie(t, "temporary@example.com", "temporarypw!")
	secret := fixture.issueToken(t, settledCookie, "admin", "read", "ingest", "project_sync")

	stored, err := fixture.credentials.ByUserID(ctx, member.ID())
	require.NoError(t, err)
	hash, err := fixture.hasher.Hash(authenticationtest.Password(t, "replacedpw!"))
	require.NoError(t, err)
	require.NoError(t, stored.ReplaceWithTemporary(hash, testNow))
	stored.ClearEvents()
	require.NoError(t, fixture.credentials.Save(ctx, stored))

	routes, ok := fixture.mux.(chi.Routes)
	require.True(t, ok, "the mux must be a chi router")
	var keys []string
	require.NoError(t, chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		keys = append(keys, method+" "+route)
		return nil
	}))
	sort.Strings(keys)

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
				res := fixture.call(method, concretePath(pattern), apply)
				if want == open || routesOpenToWhoMustChangeThePassword[key] {
					assert.NotContains(t, res.Body.String(), mustChangeTitle, key)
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
	seedUser(t, ctx, fixture.users, fixture.credentials, fixture.hasher, home, "must@example.com", "Must", uservo.RoleAdmin, "temporarypw!")
	member, err := fixture.users.ByEmail(ctx, home.ID(), mustEmail(t, "must@example.com"))
	require.NoError(t, err)
	stored, err := fixture.credentials.ByUserID(ctx, member.ID())
	require.NoError(t, err)
	hash, err := fixture.hasher.Hash(authenticationtest.Password(t, "replacedpw!"))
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
