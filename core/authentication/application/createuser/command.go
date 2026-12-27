package createuser

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const DefaultRole = "viewer"

type Command struct {
	tenantID           tenant.TenantID
	email              string
	displayName        string
	role               string
	password           password.Password
	mustChangePassword bool
	occurredAt         time.Time
	completing         bool
}

func NewCommand(tenantID, email, displayName, role, plainPassword string, mustChangePassword bool, occurredAt time.Time) (Command, error) {
	chosen, err := password.NewPassword(plainPassword)
	if err != nil {
		return Command{}, fmt.Errorf("%w: password: %w", ErrInvalidCommand, err)
	}
	parsedID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(email) == "" {
		return Command{}, fmt.Errorf("%w: email must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(displayName) == "" {
		return Command{}, fmt.Errorf("%w: displayName must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(role) == "" {
		return Command{}, fmt.Errorf("%w: role must not be empty", ErrInvalidCommand)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{
		tenantID:           parsedID,
		email:              email,
		displayName:        displayName,
		role:               role,
		password:           chosen,
		mustChangePassword: mustChangePassword,
		occurredAt:         occurredAt,
	}, nil
}

func (c Command) ToComplete() Command {
	c.completing = true
	return c
}

func (c Command) Completing() bool { return c.completing }

func (c Command) TenantID() tenant.TenantID   { return c.tenantID }
func (c Command) Email() string               { return c.email }
func (c Command) DisplayName() string         { return c.displayName }
func (c Command) Role() string                { return c.role }
func (c Command) Password() password.Password { return c.password }
func (c Command) MustChangePassword() bool    { return c.mustChangePassword }
func (c Command) OccurredAt() time.Time       { return c.occurredAt }
