package revokealltokens

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Command struct {
	tenantID   tenant.TenantID
	userID     user.UserID
	occurredAt time.Time
}

func NewCommand(tenantID, userID string, occurredAt time.Time) (Command, error) {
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
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{tenantID: parsedTenant, userID: parsedUser, occurredAt: occurredAt}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }
func (c Command) UserID() user.UserID       { return c.userID }
func (c Command) OccurredAt() time.Time     { return c.occurredAt }
