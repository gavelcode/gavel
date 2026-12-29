package v1integration_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListMyTokens_EmptyForFreshUser(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodGet, "/me/tokens", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())

	var body struct {
		Items      []any   `json:"items"`
		NextCursor *string `json:"next_cursor"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Empty(t, body.Items)
	require.Nil(t, body.NextCursor)
}

func TestListMyTokens_Unauthenticated(t *testing.T) {
	f := newTestFixture(t)
	res := f.do(t, http.MethodGet, "/me/tokens", nil, nil)
	require.Equal(t, http.StatusUnauthorized, res.Code)
}

func TestCreateMyToken_Success(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodPost, "/me/tokens", map[string]any{
		"name":   "ci",
		"scopes": []string{"ingest"},
	}, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())

	var body struct {
		ID     string   `json:"id"`
		Name   string   `json:"name"`
		Token  string   `json:"token"`
		Prefix string   `json:"prefix"`
		Scopes []string `json:"scopes"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.NotEmpty(t, body.ID)
	require.Equal(t, "ci", body.Name)
	require.NotEmpty(t, body.Token)
	require.NotEmpty(t, body.Prefix)
	require.Equal(t, []string{"ingest"}, body.Scopes)
}

func TestCreateMyToken_AdminScopeRequiresAdminRole(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, viewerEmail, viewerPassword)

	res := f.do(t, http.MethodPost, "/me/tokens", map[string]any{
		"name":   "evil",
		"scopes": []string{"admin"},
	}, cookie)
	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestCreateMyToken_ProjectSyncScopeRequiresAdminRole(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, viewerEmail, viewerPassword)

	res := fixture.do(t, http.MethodPost, "/me/tokens", map[string]any{
		"name":   "sync",
		"scopes": []string{"ingest", "project_sync"},
	}, cookie)
	require.Equal(t, http.StatusForbidden, res.Code, res.Body.String())

	listed := fixture.do(t, http.MethodGet, "/me/tokens", nil, cookie)
	var body struct {
		Items []any `json:"items"`
	}
	mustDecode(t, listed.Body.Bytes(), &body)
	require.Empty(t, body.Items)
}

func TestDeleteMyToken_Success(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	createRes := fixture.do(t, http.MethodPost, "/me/tokens", map[string]any{
		"name":   "scratch",
		"scopes": []string{"ingest"},
	}, cookie)
	require.Equal(t, http.StatusCreated, createRes.Code)
	var created struct {
		ID string `json:"id"`
	}
	mustDecode(t, createRes.Body.Bytes(), &created)

	delRes := fixture.do(t, http.MethodDelete, "/me/tokens/"+created.ID, nil, cookie)
	require.Equal(t, http.StatusNoContent, delRes.Code, delRes.Body.String())
}

func TestDeleteMyToken_NotFound(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodDelete, "/me/tokens/3bdf1c30-1234-4abc-9def-0123456789ab", nil, cookie)
	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestCreateMyToken_RefusesANameWithControlCharactersOrTooLong(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	names := map[string]string{
		"escape sequence": "ci\u001b[2Jbot",
		"newline":         "ci\nbot",
		"too long":        strings.Repeat("x", 101),
	}

	for label, name := range names {
		t.Run(label, func(t *testing.T) {
			res := fixture.do(t, http.MethodPost, "/me/tokens", map[string]any{"name": name, "scopes": []string{"read"}}, cookie)

			require.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
		})
	}
}

func TestCreateMyToken_TheRefusalOfAScopeByRoleNamesTheRoleAndTheScope(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, viewerEmail, viewerPassword)

	res := fixture.do(t, http.MethodPost, "/me/tokens", map[string]any{"name": "sync", "scopes": []string{"project_sync"}}, cookie)

	require.Equal(t, http.StatusForbidden, res.Code, res.Body.String())
	var problem struct {
		Title string `json:"title"`
	}
	mustDecode(t, res.Body.Bytes(), &problem)
	require.Equal(t, "the role viewer cannot give the scope project_sync", problem.Title)
}

func TestCreateMyToken_ATokenGivesAtMostWhatItHasAndNeverOutlastsIt(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	adminToken := fixture.issueToken(t, cookie, "admin")

	mint := func(body map[string]any) *httptest.ResponseRecorder {
		return fixture.doBearer(t, http.MethodPost, "/me/tokens", body, adminToken)
	}

	for _, scope := range []string{"ingest", "project_sync"} {
		res := mint(map[string]any{"name": "child", "scopes": []string{scope}})
		require.Equal(t, http.StatusForbidden, res.Code, scope+": "+res.Body.String())
	}
	res := mint(map[string]any{"name": "child", "scopes": []string{"read", "admin"}})
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())

	sessionRes := fixture.do(t, http.MethodPost, "/me/tokens", map[string]any{"name": "from-session", "scopes": []string{"ingest", "project_sync"}}, cookie)
	require.Equal(t, http.StatusCreated, sessionRes.Code, "a session carries everything the role may do: "+sessionRes.Body.String())
}

func TestCreateMyToken_ATokenThatEndsCannotMintOneThatNeverEnds(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	res := fixture.do(t, http.MethodPost, "/me/tokens", map[string]any{"name": "short", "scopes": []string{"admin"}, "expires_in_days": 2}, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
	var short struct {
		Token string `json:"token"`
	}
	mustDecode(t, res.Body.Bytes(), &short)

	for name, body := range map[string]map[string]any{
		"no end":    {"name": "child", "scopes": []string{"read"}},
		"later end": {"name": "child", "scopes": []string{"read"}, "expires_in_days": 30},
	} {
		refused := fixture.doBearer(t, http.MethodPost, "/me/tokens", body, short.Token)
		require.Equal(t, http.StatusForbidden, refused.Code, name+": "+refused.Body.String())
	}
	allowed := fixture.doBearer(t, http.MethodPost, "/me/tokens", map[string]any{"name": "child", "scopes": []string{"read"}, "expires_in_days": 1}, short.Token)
	require.Equal(t, http.StatusCreated, allowed.Code, allowed.Body.String())
}
