package updatequalitygate

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/reviseproject"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

type Command struct {
	tenantID   tenant.TenantID
	target     reviseproject.Target
	gatePolicy gatepolicy.Policy
}

func NewCommand(rawTenantID, rawProjectID string, input gateinput.Input) (Command, error) {
	if strings.TrimSpace(rawProjectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	projectID, err := valueobjects.ParseProjectID(rawProjectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	return newCommand(rawTenantID, reviseproject.ByID(projectID), input)
}

func NewCommandByKey(rawTenantID, rawProjectKey string, input gateinput.Input) (Command, error) {
	if strings.TrimSpace(rawProjectKey) == "" {
		return Command{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidCommand)
	}
	projectTarget, err := reviseproject.ByKeyText(rawProjectKey)
	if err != nil {
		return Command{}, fmt.Errorf("read the project key of the command: %w", err)
	}
	return newCommand(rawTenantID, projectTarget, input)
}

func newCommand(rawTenantID string, projectTarget reviseproject.Target, input gateinput.Input) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	gatePolicy, err := input.Policy()
	if err != nil {
		return Command{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	return Command{
		tenantID:   tenantID,
		target:     projectTarget,
		gatePolicy: gatePolicy,
	}, nil
}

func (c Command) TenantID() tenant.TenantID         { return c.tenantID }
func (c Command) ProjectID() valueobjects.ProjectID { return c.target.ID() }

func (c Command) ProjectKey() valueobjects.Key { return c.target.Key() }

func (c Command) Target() reviseproject.Target  { return c.target }
func (c Command) GatePolicy() gatepolicy.Policy { return c.gatePolicy }
