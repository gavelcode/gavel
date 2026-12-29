package v1integration_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
)

const (
	smallBodyLimit = 1 << 20
	largeBodyLimit = 10 << 20
)

var largeBodyRoutes = map[string]bool{
	"POST /casefiles":                true,
	"POST /casefiles/{id}/evidence":  true,
	"POST /casefiles/{id}/finalize":  true,
	"POST /casefiles/{id}/source":    true,
	"POST /projects/{key}/pleadings": true,
}

func bodyOfSize(size int) *bytes.Reader {
	padding := strings.Repeat("a", size-len(`{"x":""}`))
	return bytes.NewReader([]byte(`{"x":"` + padding + `"}`))
}

func serveBody(t *testing.T, mux http.Handler, method, pattern string, size int) *httptest.ResponseRecorder {
	t.Helper()
	_, admin := administratorSession(t)
	req := httptest.NewRequestWithContext(context.Background(), method, concreteGuardPath(pattern), bodyOfSize(size))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(admin)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestEveryRouteWithABodyLimitsIt(t *testing.T) {
	middleware, admin := administratorSession(t)
	mux := apiv1.NewMux(failingServer{}, middleware, slog.New(slog.NewTextHandler(io.Discard, nil)))
	routes, ok := mux.(chi.Routes)
	require.True(t, ok, "the mux must be a chi router")

	var keys []string
	require.NoError(t, chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
			keys = append(keys, method+" "+route)
		}
		return nil
	}))
	sort.Strings(keys)
	require.NotEmpty(t, keys)

	for _, key := range keys {
		method, pattern, _ := strings.Cut(key, " ")
		limit := smallBodyLimit
		if largeBodyRoutes[key] {
			limit = largeBodyLimit
		}
		req := httptest.NewRequestWithContext(context.Background(), method, concreteGuardPath(pattern), bodyOfSize(limit+1))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(admin)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, "%s must refuse a body over %d bytes", key, limit)
		assert.Contains(t, rec.Body.String(), "request body too large", key)
	}
}

func TestCreateSessionRefusesABodyOverTheLimitWithoutAnyOtherDetail(t *testing.T) {
	middleware, _ := administratorSession(t)
	mux := apiv1.NewMux(failingServer{}, middleware, slog.New(slog.NewTextHandler(io.Discard, nil)))

	rec := serveBody(t, mux, http.MethodPost, "/sessions", smallBodyLimit+1)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Contains(t, rec.Body.String(), "request body too large")
	assert.NotContains(t, rec.Body.String(), "decode")
}

func TestIngestAcceptsABodyBetweenTheSmallAndTheLargeLimit(t *testing.T) {
	middleware, _ := administratorSession(t)
	mux := apiv1.NewMux(failingServer{}, middleware, slog.New(slog.NewTextHandler(io.Discard, nil)))

	rec := serveBody(t, mux, http.MethodPost, "/casefiles/{id}/evidence", smallBodyLimit+1024)

	assert.NotEqual(t, http.StatusRequestEntityTooLarge, rec.Code)
}
