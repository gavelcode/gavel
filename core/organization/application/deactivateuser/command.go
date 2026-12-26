package deactivateuser

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Command struct {
	userID     user.UserID
	occurredAt time.Time
}

func NewCommand(userID string, occurredAt time.Time) (Command, error) {
	if strings.TrimSpace(userID) == "" {
		return Command{}, fmt.Errorf("%w: userID must not be empty", ErrInvalidCommand)
	}
	parsedID, err := user.ParseUserID(userID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: user id: %w", ErrInvalidCommand, err)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{userID: parsedID, occurredAt: occurredAt}, nil
}

func (c Command) UserID() user.UserID   { return c.userID }
func (c Command) OccurredAt() time.Time { return c.occurredAt }
