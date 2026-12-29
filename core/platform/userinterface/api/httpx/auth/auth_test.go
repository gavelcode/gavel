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
			"valid-token": {UserID: "u-1", TenantID: "t-1", Role: "admin", ViaAPIToken: true, Permissions: []string{"submit_results"}, APITokenID: "k-1"},
		},
	}
	cookie := auth.SessionCookie{Name: "session"}
	middleware := auth.NewMiddleware(resolver, cookie, func() time.Time { return fixedNow }, discardLogger(), permitNothing{})

	return middleware, "valid-session"
}

func TestAuthenticateWithValidCookieSetsPrincipal(t *testing.T) {
	middleware, sessionToken := newAuthFixture(t)
	var capturedPrincipal *auth.Principal
	inner := http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		capturedPrincipal, _ = auth.PrincipalFromContext(req.Context())
	})

	handler := middleware.Authenticate(inner)
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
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
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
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
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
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
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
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
	assert.Equal(t, []string{"submit_results"}, captured.Permissions)
}

func TestAuthenticateTakesTheBearerSchemeInAnyCase(t *testing.T) {
	for _, header := range []string{"bearer valid-token", "BEARER valid-token", "Bearer  valid-token"} {
		middleware, _ := newAuthFixture(t)
		var captured *auth.Principal
		handler := middleware.Authenticate(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
			captured, _ = auth.PrincipalFromContext(req.Context())
		}))
		req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
		req.Header.Set("Authorization", header)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code, header)
		require.NotNil(t, captured, header)
		assert.True(t, captured.ViaAPIToken, header)
	}
}

func TestAuthenticateTakesAnotherSchemeOrNoTokenAsNoCredential(t *testing.T) {
	for _, header := range []string{"Basic valid-token", "Bearer", "Bearer  ", "Bearervalid-token", "valid-token", ""} {
		middleware, _ := newAuthFixture(t)
		req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rec := httptest.NewRecorder()

		middleware.Authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code, header)
	}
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
	viaToken := auth.Principal{Role: "admin", MustChangePassword: true, ViaAPIToken: true, Permissions: []string{"manage_people"}}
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

type namedPermission struct{ value, words string }

func (permission namedPermission) String() string { return permission.value }
func (permission namedPermission) Words() string  { return permission.words }

var managePeople = namedPermission{value: "manage_people", words: "manage people"}

func TestRequireAllowsWhoHoldsThePermission(t *testing.T) {
	principal := &auth.Principal{Role: "viewer", Permissions: []string{"view_results", "manage_people"}}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) })
	handler := (&auth.Middleware{}).Require(managePeople)(inner)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	request = request.WithContext(auth.WithPrincipal(request.Context(), principal))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusOK, recorder.Code)
}

func TestRequireRefusesWhoLacksThePermissionAndSaysWhichInPlainWords(t *testing.T) {
	principal := &auth.Principal{Role: "admin", Permissions: []string{"view_results"}}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) })
	handler := (&auth.Middleware{}).Require(managePeople)(inner)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	request = request.WithContext(auth.WithPrincipal(request.Context(), principal))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusForbidden, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "you may not manage people")
}

func TestRequireSaysWhatAnAPITokenNeedsInsteadOfAskingForARole(t *testing.T) {
	principal := &auth.Principal{
		Role: "admin", ViaAPIToken: true, Permissions: []string{"view_results"},
		WhyNot: map[string]string{"manage_people": "it needs the admin scope"},
	}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) })
	handler := (&auth.Middleware{}).Require(managePeople)(inner)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	request = request.WithContext(auth.WithPrincipal(request.Context(), principal))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusForbidden, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "this token may not manage people: it needs the admin scope")
	assert.JSONEq(t, `{"type":"about:blank","title":"Forbidden","status":403,"detail":"this token may not manage people: it needs the admin scope","missing_permission":true}`, recorder.Body.String())
}

func TestRequireKeepsTheSimpleTextForASessionEvenWhenThereIsAReason(t *testing.T) {
	principal := &auth.Principal{Role: "viewer", Permissions: []string{"view_results"}, WhyNot: map[string]string{"manage_people": "it needs the admin scope"}}
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) })
	handler := (&auth.Middleware{}).Require(managePeople)(inner)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	request = request.WithContext(auth.WithPrincipal(request.Context(), principal))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	assert.Contains(t, recorder.Body.String(), "you may not manage people")
	assert.NotContains(t, recorder.Body.String(), "token")
}

func TestRequireRejectsNoPrincipal(t *testing.T) {
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) })
	handler := (&auth.Middleware{}).Require(managePeople)(inner)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	assert.Equal(t, http.StatusUnauthorized, recorder.Code)
}
