package removeexpiredsessions_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/removeexpiredsessions"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var testTime = time.Date(2026, time.June, 18, 12, 0, 0, 0, time.UTC)

func seed(t *testing.T, secrets *memauth.FakeSecretGenerator, sessions *memauth.SessionRepository, expiresAt time.Time) sessionvo.Token {
	t.Helper()
	token, err := secrets.NewSessionToken()
	require.NoError(t, err)
	sess, err := session.NewSession(token, user.NewUserID(uuid.New()), testTime.Add(-48*time.Hour), expiresAt, testTime.Add(-48*time.Hour))
	require.NoError(t, err)
	require.NoError(t, sessions.Save(context.Background(), sess))
	return token
}

func TestExecuteRemovesTheSessionsThatEndedBeforeTheInstant(t *testing.T) {
	sessions := memauth.NewSessionRepository()
	secrets := memauth.NewFakeSecretGenerator()
	ended := seed(t, secrets, sessions, testTime.Add(-time.Hour))
	alive := seed(t, secrets, sessions, testTime.Add(time.Hour))
	cmd, err := removeexpiredsessions.NewCommand(testTime)
	require.NoError(t, err)

	result, err := removeexpiredsessions.NewHandler(sessions).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, int64(1), result.Removed)
	_, err = sessions.ByTokenHash(context.Background(), sessionvo.HashToken(ended))
	require.ErrorIs(t, err, session.ErrNotFound)
	_, err = sessions.ByTokenHash(context.Background(), sessionvo.HashToken(alive))
	require.NoError(t, err)
}

func TestNewCommandRefusesAMissingInstant(t *testing.T) {
	_, err := removeexpiredsessions.NewCommand(time.Time{})

	require.ErrorIs(t, err, removeexpiredsessions.ErrInvalidCommand)
}

func TestNewHandlerPanicsWithoutSessions(t *testing.T) {
	assert.Panics(t, func() { removeexpiredsessions.NewHandler(nil) })
}
