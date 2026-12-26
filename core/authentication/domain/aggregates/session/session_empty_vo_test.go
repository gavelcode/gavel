package session_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestNewSessionRefusesEmptyValueObjects(t *testing.T) {
	createdAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	token, err := sessionvo.NewToken("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)

	_, err = session.NewSession(sessionvo.Token{}, uservo.NewUserID(uuid.New()), createdAt, createdAt.Add(time.Hour))
	require.ErrorIs(t, err, sessionvo.ErrInvalid, "token")
	_, err = session.NewSession(token, uservo.UserID{}, createdAt, createdAt.Add(time.Hour))
	require.ErrorIs(t, err, sessionvo.ErrInvalid, "user id")
}
