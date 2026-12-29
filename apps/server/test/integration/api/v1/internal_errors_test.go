package v1integration_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
	"github.com/usegavel/gavel/apps/server/internal/servertest"
	authadmit "github.com/usegavel/gavel/core/authentication/application/admit"
	authlogin "github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	authenticationv1 "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

const (
	guardCookie   = "gavel_session"
	guardEmail    = "admin@example.com"
	guardPassword = "hunter22!"
)

var (
	guardNow       = time.Date(2026, time.June, 6, 9, 0, 0, 0, time.UTC)
	guardParameter = regexp.MustCompile(`\{[^}]+\}`)
	leakedText     = []string{"secret_table", "pq:", "storage.go", "/srv/gavel"}
)

func administratorSession(t *testing.T) (*auth.Middleware, *http.Cookie) {
	t.Helper()
	ctx := context.Background()
	tenants, users, sessions, tokens := memorg.NewTenantRepository(), memorg.NewUserRepository(), memauth.NewSessionRepository(), memauth.NewAPITokenRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	hasher, secrets := memauth.NewFakeHasher(), memauth.NewFakeSecretGenerator()

	slug, err := tenantvo.NewSlug("default")
	require.NoError(t, err)
	home, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Default"), guardNow)
	require.NoError(t, err)
	home.ClearEvents()
	require.NoError(t, tenants.Save(ctx, home))

	email, err := uservo.NewEmail(guardEmail)
	require.NoError(t, err)
	admin, err := user.NewUser(home.ID(), email, organizationtest.UserDisplayName(t, "Admin"), uservo.RoleAdmin, guardNow)
	require.NoError(t, err)
	admin.ClearEvents()
	require.NoError(t, users.Save(ctx, admin))
	authenticationtest.Credential(t, credentials, hasher, admin.ID(), guardPassword, false, guardNow)

	cmd, err := authlogin.NewCommand("default", guardEmail, guardPassword, guardNow, time.Hour)
	require.NoError(t, err)
	session, err := authlogin.NewHandler(context.Background(), servertest.Members(tenants, users), credentials, sessions, hasher, secrets, time.Now).Execute(ctx, cmd)
	require.NoError(t, err)

	cookie := auth.SessionCookie{Name: guardCookie}
	middleware := auth.NewMiddleware(authenticationv1.NewPrincipalResolver(authadmit.NewHandler(servertest.Members(tenants, users), credentials, sessions, tokens, slog.New(slog.DiscardHandler))), cookie, func() time.Time { return guardNow }, slog.New(slog.NewTextHandler(io.Discard, nil)), authenticationv1.PasswordChangeGate{})
	return middleware, &http.Cookie{Name: guardCookie, Value: session.SessionToken}
}

func concreteGuardPath(pattern string) string {
	return guardParameter.ReplaceAllStringFunc(pattern, func(param string) string {
		if strings.Contains(param, "id") {
			return uuid.NewString()
		}
		return "x"
	})
}

func TestNoRouteShowsAnInternalErrorToTheCaller(t *testing.T) {
	middleware, admin := administratorSession(t)
	var logs strings.Builder
	mux := apiv1.NewMux(failingServer{}, middleware, slog.New(slog.NewTextHandler(&logs, nil)))
	routes, ok := mux.(chi.Routes)
	require.True(t, ok, "the mux must be a chi router")

	var keys []string
	require.NoError(t, chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		keys = append(keys, method+" "+route)
		return nil
	}))
	sort.Strings(keys)
	require.NotEmpty(t, keys)

	internal := 0
	for _, key := range keys {
		method, pattern, _ := strings.Cut(key, " ")
		req := httptest.NewRequestWithContext(context.Background(), method, concreteGuardPath(pattern), strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(admin)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		for _, fragment := range leakedText {
			assert.NotContains(t, rec.Body.String(), fragment, "%s answered %d showing %q", key, rec.Code, fragment)
		}
		if rec.Code == http.StatusInternalServerError {
			internal++
			assert.Contains(t, rec.Body.String(), "internal error, reference ", key)
		}
	}
	assert.Greater(t, internal, len(keys)/2, "most routes must reach the failing server, otherwise this guard checks nothing")
	assert.Contains(t, logs.String(), "secret_table", "the whole error belongs in the server log")
}

func TestARouteAnswersTheStatusOfTheKindOfItsError(t *testing.T) {
	middleware, admin := administratorSession(t)
	scenarios := []struct {
		name string
		kind failure.Kind
		want int
	}{
		{name: "validation", kind: failure.Validation, want: http.StatusBadRequest},
		{name: "notFound", kind: failure.NotFound, want: http.StatusNotFound},
		{name: "conflict", kind: failure.Conflict, want: http.StatusConflict},
		{name: "forbidden", kind: failure.Forbidden, want: http.StatusForbidden},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			server := failingServerOfReason{err: failure.New("the reason", scenario.kind)}
			mux := apiv1.NewMux(server, middleware, slog.New(slog.NewTextHandler(io.Discard, nil)))
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/gavelspaces", nil)
			req.AddCookie(admin)
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			assert.Equal(t, scenario.want, rec.Code)
			assert.Contains(t, rec.Body.String(), "the reason")
		})
	}
}
