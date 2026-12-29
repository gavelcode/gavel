package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type PasswordCredentialRepo struct {
	db database.Querier
}

var _ repositories.PasswordCredentialRepository = (*PasswordCredentialRepo)(nil)

func NewPasswordCredentialRepo(db database.Querier) *PasswordCredentialRepo {
	return &PasswordCredentialRepo{db: db}
}

func (r *PasswordCredentialRepo) Save(ctx context.Context, credential passwordcredential.PasswordCredential) error {
	var lastAttempt any
	if !credential.LastFailureAt().IsZero() {
		lastAttempt = credential.LastFailureAt()
	}
	var result sql.Result
	var err error
	if credential.Version() == 0 {
		result, err = r.db.ExecContext(ctx, `
			INSERT INTO authentication_password_credentials (
				user_id, password_hash, must_change, changed_at, failed_attempts, last_failure_at, version
			) VALUES (?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT (user_id) DO NOTHING
		`, credential.UserID().UUID(), credential.Hash().String(), credential.MustChange(),
			credential.ChangedAt(), credential.FailedAttempts(), lastAttempt)
	} else {
		result, err = r.db.ExecContext(ctx, `
			UPDATE authentication_password_credentials
			SET password_hash = ?, must_change = ?, changed_at = ?, failed_attempts = ?, last_failure_at = ?,
			    version = version + 1
			WHERE user_id = ? AND version = ?
		`, credential.Hash().String(), credential.MustChange(), credential.ChangedAt(),
			credential.FailedAttempts(), lastAttempt, credential.UserID().UUID(), credential.Version())
	}
	if err != nil {
		return fmt.Errorf("save password credential: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("save password credential: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s at version %d", passwordcredential.ErrConcurrentUpdate, credential.UserID(), credential.Version())
	}
	return nil
}

func (r *PasswordCredentialRepo) ByUserID(ctx context.Context, userID uservo.UserID) (passwordcredential.PasswordCredential, error) {
	var userIDVal uuid.UUID
	var hashRaw string
	var mustChange bool
	var changedAt sql.NullTime
	var attempts, version int
	var lastAttempt sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id, password_hash, must_change, changed_at, failed_attempts, last_failure_at, version
		FROM authentication_password_credentials
		WHERE user_id = ?
	`, userID.UUID()).Scan(&userIDVal, &hashRaw, &mustChange, &changedAt, &attempts, &lastAttempt, &version)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return passwordcredential.PasswordCredential{}, fmt.Errorf("%w: %s", passwordcredential.ErrNotFound, userID)
		}
		return passwordcredential.PasswordCredential{}, fmt.Errorf("scan password credential: %w", err)
	}
	hash, err := password.NewPasswordHash(hashRaw)
	if err != nil {
		return passwordcredential.PasswordCredential{}, database.Unreadable("password of user "+userID.String(), fmt.Errorf("hash: %w", err))
	}
	origin := password.ChosenOrigin()
	if mustChange {
		origin = password.TemporaryOrigin()
	}
	credential, err := passwordcredential.ReconstitutePasswordCredential(
		uservo.NewUserID(userIDVal), hash, origin, changedAt.Time, attempts, lastAttempt.Time, version)
	if err != nil {
		return passwordcredential.PasswordCredential{}, database.Unreadable("password of user "+userID.String(), fmt.Errorf("reconstitute: %w", err))
	}
	return credential, nil
}
