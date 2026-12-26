package session

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/domain/event"
)

type Session struct {
	id         sessionvo.SessionID
	tokenHash  sessionvo.TokenHash
	userID     user.UserID
	userAgent  sessionvo.UserAgent
	ipAddress  sessionvo.IPAddress
	createdAt  time.Time
	expiresAt  time.Time
	lastSeenAt time.Time
	isRevoked  bool
	events     []event.DomainEvent
}

func NewSession(token sessionvo.Token, userID user.UserID, userAgent sessionvo.UserAgent, ipAddress sessionvo.IPAddress, createdAt, expiresAt time.Time) (Session, error) {
	if createdAt.IsZero() {
		return Session{}, fmt.Errorf("%w: createdAt must not be zero", sessionvo.ErrInvalid)
	}
	if expiresAt.IsZero() {
		return Session{}, fmt.Errorf("%w: expiresAt must not be zero", sessionvo.ErrInvalid)
	}
	if !expiresAt.After(createdAt) {
		return Session{}, fmt.Errorf("%w: expiresAt must be strictly after createdAt", sessionvo.ErrInvalid)
	}
	hash := sessionvo.HashToken(token)
	sessionID := sessionvo.NewSessionID(uuid.New())
	return Session{
		id:         sessionID,
		tokenHash:  hash,
		userID:     userID,
		userAgent:  userAgent,
		ipAddress:  ipAddress,
		createdAt:  createdAt,
		expiresAt:  expiresAt,
		lastSeenAt: createdAt,
		events:     []event.DomainEvent{NewCreated(sessionID, hash, userID, expiresAt, createdAt)},
	}, nil
}

func ReconstituteSession(sessionID sessionvo.SessionID, tokenHash sessionvo.TokenHash, userID user.UserID, userAgent, ipAddress string, createdAt, expiresAt, lastSeenAt time.Time, isRevoked bool) (Session, error) {
	if createdAt.IsZero() {
		return Session{}, fmt.Errorf("%w: createdAt must not be zero", sessionvo.ErrInvalid)
	}
	if expiresAt.IsZero() {
		return Session{}, fmt.Errorf("%w: expiresAt must not be zero", sessionvo.ErrInvalid)
	}
	if lastSeenAt.IsZero() {
		return Session{}, fmt.Errorf("%w: lastSeenAt must not be zero", sessionvo.ErrInvalid)
	}
	return Session{
		id:         sessionID,
		tokenHash:  tokenHash,
		userID:     userID,
		userAgent:  sessionvo.NewUserAgent(userAgent),
		ipAddress:  sessionvo.NewIPAddress(ipAddress),
		createdAt:  createdAt,
		expiresAt:  expiresAt,
		lastSeenAt: lastSeenAt,
		isRevoked:  isRevoked,
	}, nil
}

func (s *Session) ID() sessionvo.SessionID        { return s.id }
func (s *Session) TokenHash() sessionvo.TokenHash { return s.tokenHash }
func (s *Session) UserID() user.UserID            { return s.userID }
func (s *Session) UserAgent() string              { return s.userAgent.String() }
func (s *Session) IPAddress() string              { return s.ipAddress.String() }
func (s *Session) CreatedAt() time.Time           { return s.createdAt }
func (s *Session) ExpiresAt() time.Time           { return s.expiresAt }
func (s *Session) LastSeenAt() time.Time          { return s.lastSeenAt }
func (s *Session) IsRevoked() bool                { return s.isRevoked }

func (s *Session) IsExpired(referenceTime time.Time) bool {
	if s.isRevoked {
		return true
	}
	return !referenceTime.Before(s.expiresAt)
}

func (s *Session) Touch(at time.Time) error {
	if at.IsZero() {
		return fmt.Errorf("%w: touch timestamp must not be zero", sessionvo.ErrInvalid)
	}
	s.lastSeenAt = at
	return nil
}

func (s *Session) Revoke(occurredAt time.Time) error {
	if s.isRevoked {
		return fmt.Errorf("%w: session is already revoked", sessionvo.ErrInvalid)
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
