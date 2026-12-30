package resetpassword

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Command struct {
	tenantID   tenant.TenantID
	userID     user.UserID
	actorID    user.UserID
	temporary  password.Password
	asker      user.Permissions
	occurredAt time.Time
}

func NewCommand(tenantID, userID, actorID, temporaryPassword string, asker []string, occurredAt time.Time) (Command, error) {
	chosen, err := password.NewPassword(temporaryPassword)
	if err != nil {
		return Command{}, fmt.Errorf("%w: password: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	parsedTenant, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(userID) == "" {
		return Command{}, fmt.Errorf("%w: userID must not be empty", ErrInvalidCommand)
	}
	parsedUser, err := user.ParseUserID(userID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: user id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(actorID) == "" {
		return Command{}, fmt.Errorf("%w: actorID must not be empty", ErrInvalidCommand)
	}
	parsedActor, err := user.ParseUserID(actorID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: actor id: %w", ErrInvalidCommand, err)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{tenantID: parsedTenant, userID: parsedUser, actorID: parsedActor, temporary: chosen, asker: user.PermissionsNamed(asker), occurredAt: occurredAt}, nil
}

func (c Command) TenantID() tenant.TenantID    { return c.tenantID }
func (c Command) UserID() user.UserID          { return c.userID }
func (c Command) ActorID() user.UserID         { return c.actorID }
func (c Command) Temporary() password.Password { return c.temporary }
func (c Command) Asker() user.Permissions      { return c.asker }
func (c Command) OccurredAt() time.Time        { return c.occurredAt }
