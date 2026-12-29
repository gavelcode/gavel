package session_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestReconstituteSessionRefusesWhatANewSessionCouldNotBe(t *testing.T) {
	hash, err := sessionvo.NewTokenHash(validHash)
	require.NoError(t, err)
	identity := sessionvo.NewSessionID(uuid.New())
	end := testTime.Add(time.Hour)
	tests := map[string]func() (session.Session, error){
		"id": func() (session.Session, error) {
			return session.ReconstituteSession(sessionvo.SessionID{}, hash, mustUserID(t), testTime, end, testTime, false)
		},
		"token hash": func() (session.Session, error) {
			return session.ReconstituteSession(identity, sessionvo.TokenHash{}, mustUserID(t), testTime, end, testTime, false)
		},
		"user": func() (session.Session, error) {
			return session.ReconstituteSession(identity, hash, user.UserID{}, testTime, end, testTime, false)
		},
		"an end equal to the start": func() (session.Session, error) {
			return session.ReconstituteSession(identity, hash, mustUserID(t), testTime, testTime, testTime, false)
		},
		"an end before the start": func() (session.Session, error) {
			return session.ReconstituteSession(identity, hash, mustUserID(t), testTime, testTime.Add(-time.Hour), testTime, false)
		},
	}
	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := build()
			require.ErrorIs(t, err, sessionvo.ErrInvalid)
		})
	}
}
