package session

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/event"
)

type Session struct {
	id            sessionvo.SessionID
	tokenHash     sessionvo.TokenHash
	userID        user.UserID
	createdAt     time.Time
	expiresAt     time.Time
	passwordSetAt time.Time
	isRevoked     bool
	events        []event.DomainEvent
}

func NewSession(token sessionvo.Token, userID user.UserID, createdAt, expiresAt, passwordSetAt time.Time) (Session, error) {
	if token.IsZero() {
		return Session{}, fmt.Errorf("%w: a session needs its token", sessionvo.ErrInvalid)
	}
	if userID.IsZero() {
		return Session{}, fmt.Errorf("%w: a session belongs to a user", sessionvo.ErrInvalid)
	}
	if createdAt.IsZero() {
		return Session{}, fmt.Errorf("%w: createdAt must not be zero", sessionvo.ErrInvalid)
	}
	if expiresAt.IsZero() {
		return Session{}, fmt.Errorf("%w: expiresAt must not be zero", sessionvo.ErrInvalid)
	}
	if passwordSetAt.IsZero() {
		return Session{}, fmt.Errorf("%w: a session belongs to the password it was opened with", sessionvo.ErrInvalid)
	}
	if !expiresAt.After(createdAt) {
		return Session{}, fmt.Errorf("%w: expiresAt must be strictly after createdAt", sessionvo.ErrInvalid)
	}
	hash := sessionvo.HashToken(token)
	sessionID := sessionvo.NewSessionID(uuid.New())
	return Session{
		id:            sessionID,
		tokenHash:     hash,
		userID:        userID,
		createdAt:     createdAt,
		expiresAt:     expiresAt,
		passwordSetAt: passwordSetAt,
		events:        []event.DomainEvent{NewCreated(sessionID, hash, userID, expiresAt, createdAt)},
	}, nil
}

func ReconstituteSession(sessionID sessionvo.SessionID, tokenHash sessionvo.TokenHash, userID user.UserID, createdAt, expiresAt, passwordSetAt time.Time, isRevoked bool) (Session, error) {
	if createdAt.IsZero() {
		return Session{}, fmt.Errorf("%w: createdAt must not be zero", sessionvo.ErrInvalid)
	}
	if expiresAt.IsZero() {
		return Session{}, fmt.Errorf("%w: expiresAt must not be zero", sessionvo.ErrInvalid)
	}
	if passwordSetAt.IsZero() {
		return Session{}, fmt.Errorf("%w: passwordSetAt must not be zero", sessionvo.ErrInvalid)
	}
	return Session{
		id:            sessionID,
		tokenHash:     tokenHash,
		userID:        userID,
		createdAt:     createdAt,
		expiresAt:     expiresAt,
		passwordSetAt: passwordSetAt,
		isRevoked:     isRevoked,
	}, nil
}

func (s *Session) ID() sessionvo.SessionID        { return s.id }
func (s *Session) TokenHash() sessionvo.TokenHash { return s.tokenHash }
func (s *Session) UserID() user.UserID            { return s.userID }
func (s *Session) CreatedAt() time.Time           { return s.createdAt }
func (s *Session) ExpiresAt() time.Time           { return s.expiresAt }
func (s *Session) PasswordSetAt() time.Time       { return s.passwordSetAt }
func (s *Session) IsRevoked() bool                { return s.isRevoked }

func (s *Session) IsExpired(referenceTime time.Time) bool {
	if s.isRevoked {
		return true
	}
	return !referenceTime.Before(s.expiresAt)
}

func (s *Session) Revoke(occurredAt time.Time) error {
	if s.isRevoked {
		return sessionvo.ErrAlreadyRevoked
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", sessionvo.ErrInvalid)
	}
	s.isRevoked = true
	s.events = append(s.events, NewRevoked(s.id, s.tokenHash, occurredAt))
	return nil
}

func (s *Session) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(s.events))
	copy(copied, s.events)
	return copied
}

func (s *Session) ClearEvents() {
	s.events = nil
}
