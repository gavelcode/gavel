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
