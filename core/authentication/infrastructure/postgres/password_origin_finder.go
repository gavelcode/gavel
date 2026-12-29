package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/tokenstanding"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var _ tokenstanding.Finder = (*PasswordOriginFinder)(nil)

type PasswordOriginFinder struct {
	db *database.DB
}

func NewPasswordOriginFinder(db *database.DB) *PasswordOriginFinder {
	return &PasswordOriginFinder{db: db}
}

func (f *PasswordOriginFinder) PasswordOrigin(ctx context.Context, userID uservo.UserID) (password.Origin, error) {
	var mustChange bool
	err := f.db.QueryRowContext(ctx,
		`SELECT must_change FROM authentication_password_credentials WHERE user_id = ?`, userID.UUID()).Scan(&mustChange)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return password.Origin{}, fmt.Errorf("%w: %s", passwordcredential.ErrNotFound, userID)
		}
		return password.Origin{}, fmt.Errorf("read who set the password of %s: %w", userID, err)
	}
	if mustChange {
		return password.TemporaryOrigin(), nil
	}
	return password.ChosenOrigin(), nil
}
