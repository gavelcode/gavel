package v1integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryListRefusesACursorThatIsNotANextCursor(t *testing.T) {
	operations := operationsDeclaringLimit(t)
	require.GreaterOrEqual(t, len(operations), 8)

	for _, operation := range operations {
		if operation.path == "/search" {
			continue
		}
		t.Run(operation.id, func(t *testing.T) {
			fixture := newTestFixture(t)
			cookie := fixture.loginCookie(t, adminEmail, adminPassword)
			projectID := seedProject(fixture, "core", "Core")
			path := strings.ReplaceAll(exampleRequestPath(operation.path), "00000000-0000-0000-0000-000000000001", fixture.viewer.ID().String())

			res := fixture.do(t, http.MethodGet, path+"?"+url.Values{"cursor": {"zzz"}, "project_id": {projectID}}.Encode(), nil, cookie)

			assert.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
			assert.Contains(t, res.Body.String(), "next_cursor")
		})
	}
}
