package repositories

import (
	"context"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type SessionRepository interface {
	Save(ctx context.Context, sess session.Session) error
	ByTokenHash(ctx context.Context, hash sessionvo.TokenHash) (session.Session, error)
	DeleteAllForUser(ctx context.Context, userID user.UserID) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}
