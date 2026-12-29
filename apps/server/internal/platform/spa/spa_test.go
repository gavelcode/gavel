package spa_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/apps/server/internal/platform/spa"
)

func TestHandlerServesExistingFile(t *testing.T) {
	frontend := fstest.MapFS{
		"index.html":       {Data: []byte("<html>app</html>")},
		"assets/style.css": {Data: []byte("body{}")},
	}
	handler := spa.Handler(frontend, slog.New(slog.DiscardHandler))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/assets/style.css", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "body{}")
}

func TestHandlerFallsBackToIndex(t *testing.T) {
	frontend := fstest.MapFS{
		"index.html": {Data: []byte("<html>app</html>")},
	}
	handler := spa.Handler(frontend, slog.New(slog.DiscardHandler))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/some/deep/route", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<html>app</html>")
}

func TestHandlerServesRootAsIndex(t *testing.T) {
	frontend := fstest.MapFS{
		"index.html": {Data: []byte("<html>root</html>")},
	}
	handler := spa.Handler(frontend, slog.New(slog.DiscardHandler))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<html>root</html>")
}

func TestHandlerFixesTheTypeOfEachAssetTheBuildProduces(t *testing.T) {
	types := map[string]string{
		"assets/app.js":     "text/javascript; charset=utf-8",
		"assets/app.mjs":    "text/javascript; charset=utf-8",
		"assets/app.css":    "text/css; charset=utf-8",
		"assets/app.js.map": "application/json",
		"icons.svg":         "image/svg+xml",
		"favicon.ico":       "image/x-icon",
		"logo.png":          "image/png",
		"logo.webp":         "image/webp",
		"fonts/a.woff":      "font/woff",
		"fonts/a.woff2":     "font/woff2",
		"fonts/a.ttf":       "font/ttf",
		"site.webmanifest":  "application/manifest+json",
		"data.json":         "application/json",
	}
	frontend := fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}
	for name := range types {
		frontend[name] = &fstest.MapFile{Data: []byte("x")}
	}
	handler := spa.Handler(frontend, slog.New(slog.DiscardHandler))

	for name, want := range types {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/"+name, nil))

		assert.Equal(t, http.StatusOK, rec.Code, name)
		assert.Equal(t, want, rec.Header().Get("Content-Type"), name)
	}
}

func TestHandlerFallbackIsHTML(t *testing.T) {
	handler := spa.Handler(fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/some/route", nil))

	assert.Equal(t, "text/html; charset=utf-8", rec.Header().Get("Content-Type"))
}

func TestHandlerRefusesAWriteInsteadOfAnsweringThePage(t *testing.T) {
	handler := spa.Handler(fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, slog.New(slog.DiscardHandler))

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, target := range []string{"/projects", "/gavelspaces/x", "/"} {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, target, nil))

			assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, method+" "+target)
			assert.Equal(t, "GET, HEAD", rec.Header().Get("Allow"), method+" "+target)
		}
	}
}

func TestHandlerAnswersHeadOfAPage(t *testing.T) {
	handler := spa.Handler(fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodHead, "/some/route", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestHandlerDoesNotAnswerTheApiWithThePage(t *testing.T) {
	handler := spa.Handler(fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, slog.New(slog.DiscardHandler))

	for _, target := range []string{"/api", "/api/", "/api/v1/nothing", "/api/v9/projects"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil))

		assert.Equal(t, http.StatusNotFound, rec.Code, target)
		assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"), target)
		assert.NotContains(t, rec.Body.String(), "<html>", target)
	}
}

func TestHandlerDoesNotAnswerAMissingAssetWithThePage(t *testing.T) {
	handler := spa.Handler(fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/assets/old-hash.js", nil))

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.NotContains(t, rec.Body.String(), "<html>")
}

type goneClient struct{ header http.Header }

func (c *goneClient) Header() http.Header       { return c.header }
func (c *goneClient) WriteHeader(int)           {}
func (c *goneClient) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestHandlerLogsARefusalThatNobodyReceived(t *testing.T) {
	var logged bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
	handler := spa.Handler(fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}}, logger)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/anything", nil)
	handler.ServeHTTP(&goneClient{header: http.Header{}}, req)

	assert.Contains(t, logged.String(), "the response was not delivered")
	assert.Contains(t, logged.String(), "broken pipe")
}

func TestHandlerRequiresALogger(t *testing.T) {
	assert.PanicsWithValue(t, "spa: logger is required", func() {
		spa.Handler(fstest.MapFS{}, nil)
	})
}
