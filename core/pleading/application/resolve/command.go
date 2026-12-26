package resolve

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

type Command struct {
	tenantID   tenant.TenantID
	pleadingID valueobjects.PleadingID
	outcome    string
}

var validOutcomes = map[string]struct{}{
	"merged": {},
	"closed": {},
}

func NewCommand(tenantID, pleadingID, outcome string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	parsedTenantID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(pleadingID) == "" {
		return Command{}, fmt.Errorf("%w: pleadingID must not be empty", ErrInvalidCommand)
	}
	parsedID, err := valueobjects.ParsePleadingID(pleadingID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: pleading id: %w", ErrInvalidCommand, err)
	}
	if _, ok := validOutcomes[outcome]; !ok {
		return Command{}, fmt.Errorf("%w: outcome must be merged or closed (got %q)", ErrInvalidCommand, outcome)
	}
	return Command{tenantID: parsedTenantID, pleadingID: parsedID, outcome: outcome}, nil
}

func (c Command) TenantID() tenant.TenantID           { return c.tenantID }
func (c Command) PleadingID() valueobjects.PleadingID { return c.pleadingID }
func (c Command) Outcome() string                     { return c.outcome }
