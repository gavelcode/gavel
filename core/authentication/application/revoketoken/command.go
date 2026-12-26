package revoketoken

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Command struct {
	tokenID      apitoken.APITokenID
	callerUserID user.UserID
	occurredAt   time.Time
}

func NewCommand(tokenID, callerUserID string, occurredAt time.Time) (Command, error) {
	if strings.TrimSpace(tokenID) == "" {
		return Command{}, fmt.Errorf("%w: tokenID must not be empty", ErrInvalidCommand)
	}
	parsedID, err := apitoken.ParseAPITokenID(tokenID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: token id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(callerUserID) == "" {
		return Command{}, fmt.Errorf("%w: callerUserID must not be empty", ErrInvalidCommand)
	}
	callerID, err := user.ParseUserID(callerUserID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: caller user id: %w", ErrInvalidCommand, err)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{tokenID: parsedID, callerUserID: callerID, occurredAt: occurredAt}, nil
}

func (c Command) TokenID() apitoken.APITokenID { return c.tokenID }
func (c Command) CallerUserID() user.UserID    { return c.callerUserID }
func (c Command) OccurredAt() time.Time        { return c.occurredAt }
