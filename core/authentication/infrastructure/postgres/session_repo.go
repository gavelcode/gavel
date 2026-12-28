package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type SessionRepo struct {
	db *database.DB
}

var _ repositories.SessionRepository = (*SessionRepo)(nil)

func NewSessionRepo(db *database.DB) *SessionRepo {
	return &SessionRepo{db: db}
}

func (r *SessionRepo) Save(ctx context.Context, sess session.Session) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO iam_sessions (id, token_hash, user_id, created_at, expires_at, password_set_at, is_revoked)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			is_revoked = EXCLUDED.is_revoked,
			expires_at = EXCLUDED.expires_at
	`,
		sess.ID().UUID(), sess.TokenHash().String(), sess.UserID().UUID(),
		sess.CreatedAt(), sess.ExpiresAt(), sess.PasswordSetAt(), sess.IsRevoked(),
	)
	if err != nil {
		return fmt.Errorf("save session: %w", err)
	}
	return nil
}

func (r *SessionRepo) ByTokenHash(ctx context.Context, hash sessionvo.TokenHash) (session.Session, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, token_hash, user_id, created_at, expires_at, password_set_at, is_revoked
		FROM iam_sessions
		WHERE token_hash = ?
	`, hash.String())

	var idVal, userIDVal uuid.UUID
	var tokenHashRaw string
	var createdAt, expiresAt, passwordSetAt sql.NullTime
	var isRevoked bool
	if err := row.Scan(&idVal, &tokenHashRaw, &userIDVal, &createdAt, &expiresAt, &passwordSetAt, &isRevoked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return session.Session{}, fmt.Errorf("%w", session.ErrNotFound)
		}
		return session.Session{}, fmt.Errorf("scan session: %w", err)
	}

	tokenHash, err := sessionvo.NewTokenHash(tokenHashRaw)
	if err != nil {
		return session.Session{}, database.Unreadable("session "+idVal.String(), fmt.Errorf("token hash: %w", err))
	}
	id := sessionvo.NewSessionID(idVal)
	userID := user.NewUserID(userIDVal)
	sess, err := session.ReconstituteSession(id, tokenHash, userID, createdAt.Time, expiresAt.Time, passwordSetAt.Time, isRevoked)
	if err != nil {
		return session.Session{}, database.Unreadable("session "+idVal.String(), fmt.Errorf("reconstitute: %w", err))
	}
	return sess, nil
}

func (r *SessionRepo) DeleteAllForUser(ctx context.Context, userID user.UserID) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM iam_sessions WHERE user_id = ?`, userID.UUID())
	if err != nil {
		return fmt.Errorf("delete sessions for user: %w", err)
	}
	return nil
}

func (r *SessionRepo) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM iam_sessions WHERE is_revoked = true OR expires_at <= ?`, before)
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	deleted, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count expired sessions: %w", err)
	}
	return deleted, nil
}
