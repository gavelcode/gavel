package updatequalitygate

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

type Command struct {
	tenantID   tenant.TenantID
	projectID  valueobjects.ProjectID
	gatePolicy gatepolicy.Policy
}

func NewCommand(rawTenantID, rawProjectID string, input gateinput.Input) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(rawProjectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	projectID, err := valueobjects.ParseProjectID(rawProjectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	gatePolicy, err := input.Policy()
	if err != nil {
		return Command{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	return Command{
		tenantID:   tenantID,
		projectID:  projectID,
		gatePolicy: gatePolicy,
	}, nil
}

func (c Command) TenantID() tenant.TenantID         { return c.tenantID }
func (c Command) ProjectID() valueobjects.ProjectID { return c.projectID }
func (c Command) GatePolicy() gatepolicy.Policy     { return c.gatePolicy }
