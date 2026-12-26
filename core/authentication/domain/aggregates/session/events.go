package session

import (
	"time"

	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const (
	EventNameCreated = "authentication.session_created"
	EventNameRevoked = "authentication.session_revoked"
)

type Created struct {
	sessionID  sessionvo.SessionID
	tokenHash  sessionvo.TokenHash
	userID     user.UserID
	expiresAt  time.Time
	occurredAt time.Time
}

func NewCreated(sessionID sessionvo.SessionID, tokenHash sessionvo.TokenHash, userID user.UserID, expiresAt, occurredAt time.Time) Created {
	return Created{sessionID: sessionID, tokenHash: tokenHash, userID: userID, expiresAt: expiresAt, occurredAt: occurredAt}
}

func (e Created) EventName() string              { return EventNameCreated }
func (e Created) OccurredAt() time.Time          { return e.occurredAt }
func (e Created) SessionID() sessionvo.SessionID { return e.sessionID }
func (e Created) TokenHash() sessionvo.TokenHash { return e.tokenHash }
func (e Created) UserID() user.UserID            { return e.userID }
func (e Created) ExpiresAt() time.Time           { return e.expiresAt }

type Revoked struct {
	sessionID  sessionvo.SessionID
	tokenHash  sessionvo.TokenHash
	occurredAt time.Time
}

func NewRevoked(sessionID sessionvo.SessionID, tokenHash sessionvo.TokenHash, occurredAt time.Time) Revoked {
	return Revoked{sessionID: sessionID, tokenHash: tokenHash, occurredAt: occurredAt}
}

func (e Revoked) EventName() string              { return EventNameRevoked }
func (e Revoked) OccurredAt() time.Time          { return e.occurredAt }
func (e Revoked) SessionID() sessionvo.SessionID { return e.sessionID }
func (e Revoked) TokenHash() sessionvo.TokenHash { return e.tokenHash }
