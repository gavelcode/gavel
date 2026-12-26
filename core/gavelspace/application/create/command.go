package create

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Command struct {
	tenantID tenant.TenantID
	name     valueobjects.GavelspaceID
}

func NewCommand(tenantID, name string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(name) == "" {
		return Command{}, fmt.Errorf("%w: name must not be empty", ErrInvalidCommand)
	}
	gavelspaceID, err := valueobjects.NewGavelspaceID(name)
	if err != nil {
		return Command{}, fmt.Errorf("%w: gavelspace name: %w", ErrInvalidCommand, err)
	}
	return Command{tenantID: tenantKey, name: gavelspaceID}, nil
}

func (c Command) TenantID() tenant.TenantID       { return c.tenantID }
func (c Command) Name() valueobjects.GavelspaceID { return c.name }
