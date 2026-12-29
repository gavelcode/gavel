package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

func TestSessionCookieSet(t *testing.T) {
	cookie := auth.SessionCookie{Name: "session", Secure: true}
	rec := httptest.NewRecorder()

	expires := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	cookie.Set(rec, "token-abc", expires)

	result := rec.Result()
	require.NoError(t, result.Body.Close())
	require.Len(t, result.Cookies(), 1)
	got := result.Cookies()[0]
	assert.Equal(t, "session", got.Name)
	assert.Equal(t, "token-abc", got.Value)
	assert.Equal(t, "/", got.Path)
	assert.True(t, got.HttpOnly)
	assert.True(t, got.Secure)
	assert.True(t, expires.Equal(got.Expires))
	assert.Equal(t, http.SameSiteLaxMode, got.SameSite)
}

func TestSessionCookieClear(t *testing.T) {
	cookie := auth.SessionCookie{Name: "session", Secure: false}
	rec := httptest.NewRecorder()

	cookie.Clear(rec)

	result := rec.Result()
	require.NoError(t, result.Body.Close())
	require.Len(t, result.Cookies(), 1)
	got := result.Cookies()[0]
	assert.Equal(t, "session", got.Name)
	assert.Equal(t, "", got.Value)
	assert.Equal(t, -1, got.MaxAge)
}

func TestSessionCookieRead(t *testing.T) {
	cookie := auth.SessionCookie{Name: "session"}
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "my-token"})

	assert.Equal(t, "my-token", cookie.Read(req))
}

func TestSessionCookieReadMissing(t *testing.T) {
	cookie := auth.SessionCookie{Name: "session"}
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)

	assert.Equal(t, "", cookie.Read(req))
}
