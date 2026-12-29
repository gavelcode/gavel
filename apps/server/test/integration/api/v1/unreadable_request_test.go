package v1integration_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
)

var goWords = regexp.MustCompile(`json:|Go struct|Go value|strconv|uuid|nmarshal|regex|ParseInt|ParseUint|ParseBool|\*|decode|CreateProjectRequest|type string|type int`)

func TestAnUnreadableRequestIsToldInTheWordsOfTheContract(t *testing.T) {
	middleware, admin := administratorSession(t)
	mux := apiv1.NewMux(failingServer{}, middleware, slog.New(slog.NewTextHandler(io.Discard, nil)))
	cases := []struct {
		name, method, target, body, want string
	}{
		{"text expected", http.MethodPost, "/projects", `{"key":5,"name":"x"}`, "key must be text"},
		{"text expected in a token", http.MethodPost, "/me/tokens", `{"name":7,"scopes":[]}`, "name must be text"},
		{"whole number expected", http.MethodPost, "/me/tokens", `{"name":"t","scopes":[],"expires_in_days":"soon"}`, "expires_in_days must be a whole number"},
		{"list expected", http.MethodPost, "/me/tokens", `{"name":"t","scopes":"all"}`, "scopes must be a list"},
		{"email", http.MethodPost, "/sessions", `{"email":"nope","password":"x"}`, "email is not a valid email"},
		{"email of a person", http.MethodPost, "/admin/users", `{"email":"nope","display_name":"x","password":"long-enough-1"}`, "email is not a valid email"},
		{"broken json", http.MethodPost, "/projects", `{"key":`, "not valid JSON"},
		{"empty body", http.MethodPost, "/projects", ``, "empty"},
		{"whole number in the query", http.MethodGet, "/projects?limit=abc", ``, "limit must be a whole number"},
		{"whole number in another query", http.MethodGet, "/casefiles?limit=abc", ``, "limit must be a whole number"},
		{"id in the query", http.MethodGet, "/casefiles?project_id=xx", ``, "project_id must be an id"},
		{"id in the path", http.MethodGet, "/casefiles/xx", ``, "id must be an id"},
		{"id in another path", http.MethodGet, "/pleadings/xx", ``, "id must be an id"},
		{"flag in the query", http.MethodGet, "/casefiles?only_state=maybe", ``, "only_state must be true or false"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(context.Background(), testCase.method, testCase.target, strings.NewReader(testCase.body))
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(admin)
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), testCase.want)
			assert.NotRegexp(t, goWords, rec.Body.String())
		})
	}
}
