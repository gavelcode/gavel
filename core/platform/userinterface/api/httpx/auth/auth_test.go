package auth_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

var fixedNow = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

type fakeResolver struct {
	cookies map[string]auth.Principal
	bearers map[string]auth.Principal
	seenAt  time.Time
}

func (f *fakeResolver) Resolve(_ context.Context, sessionCookie, bearerToken string, at time.Time) (auth.Principal, error) {
	f.seenAt = at
	if bearerToken != "" {
		if principal, ok := f.bearers[bearerToken]; ok {
			return principal, nil
		}
		return auth.Principal{}, errUnauthenticated
	}
	if principal, ok := f.cookies[sessionCookie]; ok {
		return principal, nil
	}
	return auth.Principal{}, errUnauthenticated
}

var errUnauthenticated = fmt.Errorf("no such credentials: %w", auth.ErrUnauthenticated)

func newAuthFixture(t *testing.T) (*auth.Middleware, string) {
	t.Helper()

	resolver := &fakeResolver{
		cookies: map[string]auth.Principal{
			"valid-session": {UserID: "u-1", TenantID: "t-1", Email: "auth@example.com", Role: "admin"},
		},
		bearers: map[string]auth.Principal{
			"valid-token": {UserID: "u-1", TenantID: "t-1", Role: "admin", ViaAPIToken: true, Scopes: []string{"ingest"}, APITokenID: "k-1"},
		},
	}
	cookie := auth.SessionCookie{Name: "session", TTL: 24 * time.Hour}
	middleware := auth.NewMiddleware(resolver, cookie, func() time.Time { return fixedNow }, discardLogger(), permitNothing{})

	return middleware, "valid-session"
}

func TestRequireRoleAllowsMatchingRole(t *testing.T) {
	principal := &auth.Principal{Role: "admin"}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireRole("admin")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRequireRoleRejectsWrongRole(t *testing.T) {
	principal := &auth.Principal{Role: "viewer"}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireRole("admin")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRequireRoleRejectsNoPrincipal(t *testing.T) {
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireRole("admin")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestRequireScopeOrRoleAllowsSessionWithRole(t *testing.T) {
	principal := &auth.Principal{Role: "admin", ViaAPIToken: false}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScopeOrRole("ingest", "admin")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRequireScopeOrRoleAllowsTokenWithScope(t *testing.T) {
	principal := &auth.Principal{ViaAPIToken: true, Scopes: []string{"ingest"}}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScopeOrRole("ingest", "admin")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRequireScopeOrRoleRejectsTokenMissingScope(t *testing.T) {
	principal := &auth.Principal{ViaAPIToken: true, Scopes: []string{"read"}}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScopeOrRole("ingest", "admin")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRequireScopeOrRoleRejectsSessionWrongRole(t *testing.T) {
	principal := &auth.Principal{Role: "viewer", ViaAPIToken: false}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScopeOrRole("ingest", "admin")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRequireScopeAllowsSessionUser(t *testing.T) {
	principal := &auth.Principal{Role: "admin", ViaAPIToken: false}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScope("ingest")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRequireScopeAllowsTokenWithScope(t *testing.T) {
	principal := &auth.Principal{ViaAPIToken: true, Scopes: []string{"ingest", "read"}}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScope("ingest")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRequireScopeRejectsTokenMissingScope(t *testing.T) {
	principal := &auth.Principal{ViaAPIToken: true, Scopes: []string{"read"}}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScope("ingest")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRequireScopeRejectsNoPrincipal(t *testing.T) {
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScope("ingest")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestRequireScopeOrRoleRejectsNoPrincipal(t *testing.T) {
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	middleware := (&auth.Middleware{}).RequireScopeOrRole("ingest", "admin")
	handler := middleware(inner)

	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthenticateWithValidCookieSetsPrincipal(t *testing.T) {
	middleware, sessionToken := newAuthFixture(t)
	var capturedPrincipal *auth.Principal
	inner := http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		capturedPrincipal, _ = auth.PrincipalFromContext(req.Context())
	})

	handler := middleware.Authenticate(inner)
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: sessionToken})
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, capturedPrincipal)
	assert.Equal(t, "auth@example.com", capturedPrincipal.Email)
	assert.Equal(t, "admin", capturedPrincipal.Role)
	assert.False(t, capturedPrincipal.ViaAPIToken)
}

func TestAuthenticateWithNoCredentialsReturns401(t *testing.T) {
	mw, _ := newAuthFixture(t)
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	handler := mw.Authenticate(inner)
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthenticateWithInvalidCookieReturns401(t *testing.T) {
	mw, _ := newAuthFixture(t)
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	handler := mw.Authenticate(inner)
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "invalid-token"})
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthenticateWithInvalidBearerReturns401(t *testing.T) {
	mw, _ := newAuthFixture(t)
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	handler := mw.Authenticate(inner)
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer invalid-token-here")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestNewMiddlewarePanicsOnNilResolver(t *testing.T) {
	assert.Panics(t, func() {
		auth.NewMiddleware(nil, auth.SessionCookie{}, nil, discardLogger(), permitNothing{})
	})
}

func TestNewMiddlewareDefaultsClock(t *testing.T) {
	mw := auth.NewMiddleware(&fakeResolver{}, auth.SessionCookie{Name: "s"}, nil, discardLogger(), permitNothing{})

	assert.NotNil(t, mw)
}

func TestRequireAnyScope(t *testing.T) {
	tests := []struct {
		name      string
		principal *auth.Principal
		want      int
	}{
		{name: "session", principal: &auth.Principal{Role: "viewer"}, want: http.StatusOK},
		{name: "token with the first scope", principal: &auth.Principal{ViaAPIToken: true, Scopes: []string{"read"}}, want: http.StatusOK},
		{name: "token with the second scope", principal: &auth.Principal{ViaAPIToken: true, Scopes: []string{"ingest"}}, want: http.StatusOK},
		{name: "token with neither", principal: &auth.Principal{ViaAPIToken: true, Scopes: []string{"project_sync"}}, want: http.StatusForbidden},
		{name: "token without scopes", principal: &auth.Principal{ViaAPIToken: true}, want: http.StatusForbidden},
		{name: "no principal", principal: nil, want: http.StatusUnauthorized},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusOK)
			})
			handler := (&auth.Middleware{}).RequireAnyScope("read", "ingest")(inner)
			req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
			if tcase.principal != nil {
				req = req.WithContext(auth.WithPrincipal(req.Context(), tcase.principal))
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			assert.Equal(t, tcase.want, rec.Code)
		})
	}
}

func TestRequireAnyScopeNamesTheScopesInTheRefusal(t *testing.T) {
	inner := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	handler := (&auth.Middleware{}).RequireAnyScope("read", "ingest")(inner)
	req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
	req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{ViaAPIToken: true, Scopes: []string{"project_sync"}}))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Contains(t, rec.Body.String(), "missing scope: read or ingest")
}

func TestAuthenticateWithValidBearerSetsAPITokenPrincipal(t *testing.T) {
	mw, _ := newAuthFixture(t)
	var captured *auth.Principal
	handler := mw.Authenticate(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		captured, _ = auth.PrincipalFromContext(req.Context())
	}))
	req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, captured)
	assert.True(t, captured.ViaAPIToken)
	assert.Equal(t, []string{"ingest"}, captured.Scopes)
}

func TestAuthenticateAsksTheResolverWithTheClockOfTheMiddleware(t *testing.T) {
	resolver := &fakeResolver{cookies: map[string]auth.Principal{"c": {Role: "admin"}}}
	mw := auth.NewMiddleware(resolver, auth.SessionCookie{Name: "session"}, func() time.Time { return fixedNow }, discardLogger(), permitNothing{})
	req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "c"})

	mw.Authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(httptest.NewRecorder(), req)

	assert.Equal(t, fixedNow, resolver.seenAt)
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type permitNothing struct{}

func (permitNothing) Permits(string) bool { return false }

type permitOperation string

func (p permitOperation) Permits(operation string) bool { return operation == string(p) }

func TestNewMiddlewarePanicsOnNilLoggerOrGate(t *testing.T) {
	assert.Panics(t, func() { auth.NewMiddleware(&fakeResolver{}, auth.SessionCookie{}, nil, nil, permitNothing{}) })
	assert.Panics(t, func() { auth.NewMiddleware(&fakeResolver{}, auth.SessionCookie{}, nil, discardLogger(), nil) })
}

type failingResolver struct{ err error }

func (f failingResolver) Resolve(context.Context, string, string, time.Time) (auth.Principal, error) {
	return auth.Principal{}, f.err
}

func TestAuthenticateAnswers401OnlyForWhoIsNotAuthenticated(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })

	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "unauthenticated", err: auth.ErrUnauthenticated, wantStatus: http.StatusUnauthorized},
		{name: "unauthenticated wrapped", err: fmt.Errorf("resolve the principal: %w", auth.ErrUnauthenticated), wantStatus: http.StatusUnauthorized},
		{name: "store down", err: errors.New("dial tcp 10.0.0.1:5432: connection refused"), wantStatus: http.StatusInternalServerError},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var logged strings.Builder
			logger := slog.New(slog.NewTextHandler(&logged, nil))
			mw := auth.NewMiddleware(failingResolver{err: testCase.err}, auth.SessionCookie{Name: "session"}, nil, logger, permitNothing{})
			req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
			req.AddCookie(&http.Cookie{Name: "session", Value: "c"})
			rec := httptest.NewRecorder()

			mw.Authenticate(next).ServeHTTP(rec, req)

			assert.Equal(t, testCase.wantStatus, rec.Code)
			assert.False(t, reached)
			if testCase.wantStatus == http.StatusInternalServerError {
				assert.Contains(t, rec.Body.String(), "internal error, reference ")
				assert.NotContains(t, rec.Body.String(), "10.0.0.1", "the cause stays in the log")
				assert.Contains(t, logged.String(), "connection refused")
				assert.Contains(t, logged.String(), "reference=")
			}
		})
	}
}

func TestAuthenticateAnswers401WithoutCredentialsAndNeverAsksTheResolver(t *testing.T) {
	mw := auth.NewMiddleware(failingResolver{err: errors.New("must not be asked")}, auth.SessionCookie{Name: "session"}, nil, discardLogger(), permitNothing{})
	rec := httptest.NewRecorder()

	mw.Authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), "GET", "/", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

type fixedResolver struct{ principal auth.Principal }

func (f fixedResolver) Resolve(context.Context, string, string, time.Time) (auth.Principal, error) {
	return f.principal, nil
}

func TestAuthenticateRefusesWhoMustChangeThePasswordUnlessTheOperationIsNamedAndPermitted(t *testing.T) {
	gate := permitOperation("read-profile")
	mustChange := auth.Principal{Role: "admin", MustChangePassword: true}
	viaToken := auth.Principal{Role: "admin", MustChangePassword: true, ViaAPIToken: true, Scopes: []string{"admin"}}
	tests := []struct {
		name      string
		principal auth.Principal
		operation string
		want      int
	}{
		{"settled, plain", auth.Principal{Role: "admin"}, "", http.StatusOK},
		{"settled, any operation", auth.Principal{Role: "admin"}, "other", http.StatusOK},
		{"must change, plain", mustChange, "", http.StatusForbidden},
		{"must change, permitted operation", mustChange, "read-profile", http.StatusOK},
		{"must change, operation not permitted", mustChange, "create-token", http.StatusForbidden},
		{"token must change, plain", viaToken, "", http.StatusForbidden},
		{"token must change, permitted operation", viaToken, "read-profile", http.StatusOK},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			mw := auth.NewMiddleware(fixedResolver{principal: testCase.principal}, auth.SessionCookie{Name: "session"}, nil, discardLogger(), gate)
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			handler := mw.Authenticate(next)
			if testCase.operation != "" {
				handler = mw.AuthenticateFor(testCase.operation)(next)
			}
			req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
			req.AddCookie(&http.Cookie{Name: "session", Value: "c"})
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			assert.Equal(t, testCase.want, rec.Code)
			if testCase.want == http.StatusForbidden {
				assert.Contains(t, rec.Body.String(), "the password must be changed before anything else")
			}
		})
	}
}

func TestAuthenticateDoesNotLogAClientThatHungUpAsAnInternalError(t *testing.T) {
	var logged strings.Builder
	logger := slog.New(slog.NewTextHandler(&logged, nil))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	mw := auth.NewMiddleware(failingResolver{err: fmt.Errorf("find the session: %w", context.Canceled)}, auth.SessionCookie{Name: "session"}, nil, logger, permitNothing{})
	req := httptest.NewRequestWithContext(ctx, "GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "c"})
	rec := httptest.NewRecorder()

	mw.Authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, req)

	assert.NotContains(t, logged.String(), "level=ERROR")
	assert.NotContains(t, rec.Body.String(), "internal error")
	assert.Equal(t, 499, rec.Code)
}
