package v1integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
	authchangepw "github.com/usegavel/gavel/core/authentication/application/changepassword"
	authcreateuser "github.com/usegavel/gavel/core/authentication/application/createuser"
	authissuetoken "github.com/usegavel/gavel/core/authentication/application/issuetoken"
	authlistmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	authlogin "github.com/usegavel/gavel/core/authentication/application/login"
	authlogout "github.com/usegavel/gavel/core/authentication/application/logout"
	authresolveprincipal "github.com/usegavel/gavel/core/authentication/application/resolveprincipal"
	authrevoketoken "github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	"github.com/usegavel/gavel/core/authentication/infrastructure/crypto"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	authenticationv1 "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/organization/infrastructure/bootstrap"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

type authenticationOverPostgres struct {
	mux http.Handler
	db  *database.DB
}

func newAuthenticationOverPostgres(t *testing.T) authenticationOverPostgres {
	t.Helper()
	testkit.TestDB(t)
	db, err := database.Open(context.Background(), testkit.TestDSN(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	now := func() time.Time { return time.Now().UTC() }
	tenants, users := pgorg.NewTenantRepo(db), pgorg.NewUserRepo(db)
	sessions, tokens, credentials := pgauth.NewSessionRepo(db), pgauth.NewAPITokenRepo(db), pgauth.NewPasswordCredentialRepo(db)
	hasher, secrets := argon2.New(rand.Reader), crypto.NewSecretGenerator(rand.Reader)
	members := newMembersFor(db, tenants, users)
	cookie := auth.SessionCookie{Name: "gavel_session", TTL: time.Hour}
	resolver := authenticationv1.NewPrincipalResolver(authresolveprincipal.NewHandler(members, credentials, sessions, tokens))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	middleware := auth.NewMiddleware(resolver, cookie, now, logger, authenticationv1.PasswordChangeGate{})
	server := &apiv1.Server{AuthenticationHandler: authenticationv1.New(authenticationv1.Deps{
		Login:          authlogin.NewHandler(context.Background(), members, credentials, sessions, hasher, secrets, now),
		Logout:         authlogout.NewHandler(sessions),
		ChangePassword: authchangepw.NewHandler(credentials, sessions, hasher, now),
		IssueToken:     authissuetoken.NewHandler(members, credentials, tokens, secrets),
		RevokeToken:    authrevoketoken.NewHandler(tokens),
		ListMyTokens:   authlistmytokens.NewHandler(pgauth.NewAPITokenFinder(db)),
		CreateUser:     authcreateuser.NewHandler(members, credentials, hasher),
		Cookie:         cookie,
		DefaultTenant:  bootstrap.DefaultTenantSlug,
		Now:            now,
	})}
	return authenticationOverPostgres{mux: apiv1.NewMux(server, middleware, logger), db: db}
}

func (a authenticationOverPostgres) send(t *testing.T, method, target, body string, cookie *http.Cookie, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, target, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func (a authenticationOverPostgres) loginAs(t *testing.T, password string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": bootstrap.DefaultAdminEmail, "password": password})
	require.NoError(t, err)
	return a.send(t, http.MethodPost, "/sessions", string(body), nil, "")
}

func sessionCookieOf(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "gavel_session" && cookie.Value != "" {
			return cookie
		}
	}
	require.Fail(t, "the answer has no session cookie", rec.Body.String())
	return nil
}

func TestElevenAttemptsThroughTheAPIRefuseTheRightPasswordToo(t *testing.T) {
	server := newAuthenticationOverPostgres(t)
	for attempt := 1; attempt <= 10; attempt++ {
		rec := server.loginAs(t, "not-the-password")
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d: %s", attempt, rec.Body.String())
	}

	refused := server.loginAs(t, testkit.SeedAdminPassword)

	assert.Equal(t, http.StatusUnauthorized, refused.Code, refused.Body.String())
	assert.Contains(t, refused.Body.String(), "too many attempts")
}

func TestAStoreThatIsDownIsAnInternalErrorForLoginSessionTokenAndLogout(t *testing.T) {
	server := newAuthenticationOverPostgres(t)
	first := sessionCookieOf(t, server.loginAs(t, testkit.SeedAdminPassword))
	changed := server.send(t, http.MethodPost, "/me/password", `{"current_password":"`+testkit.SeedAdminPassword+`","new_password":"settled-password-1"}`, first, "")
	require.Equal(t, http.StatusNoContent, changed.Code, changed.Body.String())
	cookie := sessionCookieOf(t, server.loginAs(t, "settled-password-1"))
	issued := server.send(t, http.MethodPost, "/me/tokens", `{"name":"ci","scopes":["read"]}`, cookie, "")
	require.Equal(t, http.StatusCreated, issued.Code, issued.Body.String())
	var created struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(issued.Body.Bytes(), &created))
	require.NoError(t, server.db.Close())

	requests := map[string]*httptest.ResponseRecorder{
		"login":       server.loginAs(t, "settled-password-1"),
		"a session":   server.send(t, http.MethodGet, "/me", "", cookie, ""),
		"a token":     server.send(t, http.MethodGet, "/me/tokens", "", nil, created.Token),
		"logging out": server.send(t, http.MethodDelete, "/sessions/current", "", cookie, ""),
	}

	for name, rec := range requests {
		assert.Equal(t, http.StatusInternalServerError, rec.Code, "%s: %s", name, rec.Body.String())
		assert.Truef(t, strings.Contains(rec.Body.String(), "internal error, reference "), "%s: %s", name, rec.Body.String())
	}
}
