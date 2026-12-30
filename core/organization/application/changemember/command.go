package changemember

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
	role       *user.Role
	active     *bool
	asker      user.Permissions
	occurredAt time.Time
}

func NewCommand(tenantID, userID string, role *string, active *bool, asker []string, occurredAt time.Time) (Command, error) {
	parsedTenant, err := tenant.ParseTenantID(strings.TrimSpace(tenantID))
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	parsedUser, err := user.ParseUserID(strings.TrimSpace(userID))
	if err != nil {
		return Command{}, fmt.Errorf("%w: user id: %w", ErrInvalidCommand, err)
	}
	if role == nil && active == nil {
		return Command{}, fmt.Errorf("%w: send a role, is_active or both", ErrInvalidCommand)
	}
	var parsedRole *user.Role
	if role != nil {
		asked, err := user.NewRole(strings.TrimSpace(*role))
		if err != nil {
			return Command{}, fmt.Errorf("%w: role: %w", ErrInvalidCommand, err)
		}
		parsedRole = &asked
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{tenantID: parsedTenant, userID: parsedUser, role: parsedRole, active: active, asker: user.PermissionsNamed(asker), occurredAt: occurredAt}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }
func (c Command) UserID() user.UserID       { return c.userID }
func (c Command) Asker() user.Permissions   { return c.asker }
func (c Command) OccurredAt() time.Time     { return c.occurredAt }

func (c Command) Role() (user.Role, bool) {
	if c.role == nil {
		return user.Role{}, false
	}
	return *c.role, true
}

func (c Command) Active() (active, asked bool) {
	if c.active == nil {
		return false, false
	}
	return *c.active, true
}

func (c Command) RoleAsked() *user.Role { return c.role }

func (c Command) ActiveAsked() *bool { return c.active }
