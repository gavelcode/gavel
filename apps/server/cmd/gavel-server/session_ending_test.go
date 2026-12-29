package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ownerSession(t *testing.T, env serverEnv) *http.Cookie {
	t.Helper()
	opened := login(t, env, "acme", "owner@acme.test", "acme-secret-1")
	require.Equal(t, http.StatusOK, opened.status, opened.body)
	return sessionOf(t, opened)
}

func answerWith(t *testing.T, env serverEnv, session *http.Cookie) int {
	t.Helper()
	return get(t, env, "/api/v1/me", session).status
}

func serverWithAnOwner(t *testing.T) (serverEnv, func()) {
	t.Helper()
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	return env, func() { require.NoError(t, started.shutDown(t)) }
}

func TestAPasswordChangedByItsOwnerEndsEverySessionOpenedBefore(t *testing.T) {
	env, stop := serverWithAnOwner(t)
	defer stop()
	changing, other := ownerSession(t, env), ownerSession(t, env)
	require.Equal(t, http.StatusOK, answerWith(t, env, other))

	changed, err := send(t, http.MethodPost, env.url+"/api/v1/me/password",
		[]byte(`{"current_password":"acme-secret-1","new_password":"acme-secret-2"}`), changing)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, changed.status, changed.body)

	assert.Equal(t, http.StatusUnauthorized, answerWith(t, env, changing))
	assert.Equal(t, http.StatusUnauthorized, answerWith(t, env, other))
}

func TestATemporaryPasswordGivenByAnAdministratorEndsTheSessionsOfThePerson(t *testing.T) {
	env, stop := serverWithAnOwner(t)
	defer stop()
	settled, err := send(t, http.MethodPost, env.url+"/api/v1/me/password",
		[]byte(`{"current_password":"acme-secret-1","new_password":"acme-secret-2"}`), ownerSession(t, env))
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, settled.status, settled.body)
	signedIn := login(t, env, "acme", "owner@acme.test", "acme-secret-2")
	require.Equal(t, http.StatusOK, signedIn.status, signedIn.body)
	admin := sessionOf(t, signedIn)
	created, err := send(t, http.MethodPost, env.url+"/api/v1/admin/users",
		[]byte(`{"email":"member@acme.test","display_name":"Member","password":"member-secret-1","role":"viewer"}`), admin)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, created.status, created.body)
	var member struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(created.body), &member))
	opened := login(t, env, "acme", "member@acme.test", "member-secret-1")
	require.Equal(t, http.StatusOK, opened.status, opened.body)
	memberSession := sessionOf(t, opened)
	require.Equal(t, http.StatusOK, answerWith(t, env, memberSession))

	given, err := send(t, http.MethodPost, env.url+"/api/v1/admin/users/"+member.ID+"/password",
		[]byte(`{"password":"temporary-pass-9"}`), admin)
	require.NoError(t, err)
	require.Less(t, given.status, http.StatusMultipleChoices, given.body)

	assert.Equal(t, http.StatusUnauthorized, answerWith(t, env, memberSession))
	assert.Equal(t, http.StatusOK, answerWith(t, env, admin), "the administrator keeps their own session")
}

func TestAPasswordSetByTheServerCommandEndsTheSessionsOfThePerson(t *testing.T) {
	env, stop := serverWithAnOwner(t)
	defer stop()
	session := ownerSession(t, env)
	require.Equal(t, http.StatusOK, answerWith(t, env, session))

	_, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "temporary-pass-9")

	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, answerWith(t, env, session))
}

func TestADeactivatedPersonLosesTheSessionsTheyHad(t *testing.T) {
	env, stop := serverWithAnOwner(t)
	defer stop()
	session := ownerSession(t, env)
	require.Equal(t, http.StatusOK, answerWith(t, env, session))

	_, err := env.database.ExecContext(context.Background(), `UPDATE iam_users SET is_active = false`)
	require.NoError(t, err)

	assert.Equal(t, http.StatusUnauthorized, answerWith(t, env, session))
}

func TestASuspendedOrganizationLosesTheSessionsOfItsPeople(t *testing.T) {
	env, stop := serverWithAnOwner(t)
	defer stop()
	session := ownerSession(t, env)
	require.Equal(t, http.StatusOK, answerWith(t, env, session))

	_, err := execute("tenant", "suspend", "--slug", "acme")
	require.NoError(t, err)

	assert.Equal(t, http.StatusUnauthorized, answerWith(t, env, session))
}
