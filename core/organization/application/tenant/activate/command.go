package activate

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Command struct {
	tenantID   tenant.TenantID
	occurredAt time.Time
}

func NewCommand(tenantID string, occurredAt time.Time) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	parsedID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{tenantID: parsedID, occurredAt: occurredAt}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }
func (c Command) OccurredAt() time.Time     { return c.occurredAt }
