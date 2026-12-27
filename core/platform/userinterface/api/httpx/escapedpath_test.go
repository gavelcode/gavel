package httpx_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func TestRouteByEscapedPathGivesTheParameterEscapedOnceWhateverTheName(t *testing.T) {
	names := []string{"plain", "100% Rust", "a%41", "a/b", "café", "x%2Fy", "100%", "q?r#s"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			var seen string
			router := chi.NewRouter()
			router.Use(httpx.RouteByEscapedPath)
			router.Get("/items/{name}", func(_ http.ResponseWriter, req *http.Request) {
				seen = chi.URLParam(req, "name")
			})
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/items/"+url.PathEscape(name), nil)

			router.ServeHTTP(httptest.NewRecorder(), req)

			unescaped, err := url.PathUnescape(seen)
			require.NoError(t, err)
			assert.Equal(t, name, unescaped)
		})
	}
}
