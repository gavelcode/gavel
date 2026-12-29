package adduser

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const DefaultRole = "viewer"

type Command struct {
	tenantID    tenant.TenantID
	email       string
	displayName string
	role        string
	occurredAt  time.Time
}

func NewCommand(tenantID, email, displayName, role string, occurredAt time.Time) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	parsedID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(email) == "" {
		return Command{}, fmt.Errorf("%w: email must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(displayName) == "" {
		return Command{}, fmt.Errorf("%w: display_name must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(role) == "" {
		return Command{}, fmt.Errorf("%w: role must not be empty", ErrInvalidCommand)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{tenantID: parsedID, email: email, displayName: displayName, role: role, occurredAt: occurredAt}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }
func (c Command) Email() string             { return c.email }
func (c Command) DisplayName() string       { return c.displayName }
func (c Command) Role() string              { return c.role }
func (c Command) OccurredAt() time.Time     { return c.occurredAt }
