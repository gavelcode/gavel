package httpx_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func TestRejectCrossOriginRefusesWhatAPageOfAnotherOriginSends(t *testing.T) {
	cases := map[string]struct {
		method  string
		headers map[string]string
		refused bool
	}{
		"form from the same site":      {http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-site"}, true},
		"form from another site":       {http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site"}, true},
		"delete from another port":     {http.MethodDelete, map[string]string{"Origin": "http://gavel.test:81"}, true},
		"put with a null origin":       {http.MethodPut, map[string]string{"Origin": "null"}, true},
		"patch from another scheme":    {http.MethodPatch, map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://gavel.test"}, true},
		"same origin":                  {http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin"}, false},
		"typed address":                {http.MethodPost, map[string]string{"Sec-Fetch-Site": "none"}, false},
		"old browser from the host":    {http.MethodPost, map[string]string{"Origin": "http://gavel.test"}, false},
		"no browser":                   {http.MethodPost, nil, false},
		"read from another site":       {http.MethodGet, map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		"preflight from another site":  {http.MethodOptions, map[string]string{"Origin": "http://gavel.test:81"}, false},
		"head from another port":       {http.MethodHead, map[string]string{"Origin": "http://gavel.test:81"}, false},
		"same-site read with a header": {http.MethodGet, map[string]string{"Sec-Fetch-Site": "same-site"}, false},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			reached := false
			inner := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
			req := httptest.NewRequestWithContext(context.Background(), scenario.method, "http://gavel.test/api/v1/admin/users", nil)
			for key, value := range scenario.headers {
				req.Header.Set(key, value)
			}
			rec := httptest.NewRecorder()

			httpx.RejectCrossOrigin(slog.Default())(inner).ServeHTTP(rec, req)

			assert.Equal(t, !scenario.refused, reached)
			if !scenario.refused {
				return
			}
			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
			var problem struct {
				Status int    `json:"status"`
				Detail string `json:"detail"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &problem))
			assert.Equal(t, http.StatusForbidden, problem.Status)
			assert.Contains(t, problem.Detail, "another origin")
		})
	}
}
