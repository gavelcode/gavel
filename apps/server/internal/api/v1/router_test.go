package v1_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	v1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
)

type goneClient struct{ header http.Header }

func (c *goneClient) Header() http.Header       { return c.header }
func (c *goneClient) WriteHeader(int)           {}
func (c *goneClient) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestRouterLogsTheAnswersThatNobodyReceived(t *testing.T) {
	cases := map[string]*http.Request{
		"health":        httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil),
		"unknown route": httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/unknown", nil),
		"unreadable body": httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/sessions",
			strings.NewReader("{")),
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			var logged bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
			router := v1.NewRouter(nil, nil, logger, nil)

			router.ServeHTTP(&goneClient{header: http.Header{}}, req)

			assert.Contains(t, logged.String(), "broken pipe")
		})
	}
}

func TestRouterRefusesAPageOfAnotherOriginBeforeAnyOperation(t *testing.T) {
	router := v1.NewRouter(nil, nil, slog.Default(), nil)
	for _, path := range []string{"/api/v1/sessions", "/api/v1/admin/users", "/api/v1/me/tokens/x", "/api/v1/unknown"} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader("{}"))
		req.Header.Set("Sec-Fetch-Site", "same-site")
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code, path)
		assert.Contains(t, rec.Body.String(), "another origin", path)
	}
}

func TestRouterAnswersTheJSONProblemForEveryAddressUnderAPIThatDoesNotExist(t *testing.T) {
	router := v1.NewRouter(nil, nil, slog.Default(), nil)
	for _, path := range []string{"/api", "/api/", "/api/nothing", "/api/v1", "/api/v1/", "/api/v1/nothing", "/api/v1/projects/x/nothing"} {
		for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodDelete} {
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, path, nil))

			assert.Equal(t, http.StatusNotFound, rec.Code, method+" "+path)
			assert.Contains(t, rec.Header().Get("Content-Type"), "application/problem+json", method+" "+path)
		}
	}
}

func TestRouterKeepsTheAllowHeaderOfAMethodThatAnAddressDoesNotHave(t *testing.T) {
	router := v1.NewRouter(nil, nil, slog.Default(), nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodDelete, "/api/v1/projects", nil))

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Equal(t, "GET, POST", rec.Header().Get("Allow"))
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/problem+json")
}
