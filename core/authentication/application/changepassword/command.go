package changepassword

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Command struct {
	userID     user.UserID
	change     password.PasswordChange
	occurredAt time.Time
}

func NewCommand(userID, currentPassword, newPassword string, occurredAt time.Time) (Command, error) {
	if strings.TrimSpace(userID) == "" {
		return Command{}, fmt.Errorf("%w: userID must not be empty", ErrInvalidCommand)
	}
	parsedID, err := user.ParseUserID(userID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: user id: %w", ErrInvalidCommand, err)
	}
	next, err := password.NewPassword(newPassword)
	if err != nil {
		return Command{}, fmt.Errorf("%w: new_password: %w", ErrInvalidCommand, err)
	}
	change, err := password.NewPasswordChange(currentPassword, next)
	if err != nil {
		return Command{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{userID: parsedID, change: change, occurredAt: occurredAt}, nil
}

func (c Command) UserID() user.UserID             { return c.userID }
func (c Command) Change() password.PasswordChange { return c.change }
func (c Command) OccurredAt() time.Time           { return c.occurredAt }
