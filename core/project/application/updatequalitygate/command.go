package updatequalitygate

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

type Command struct {
	tenantID   string
	projectID  string
	gatePolicy gatepolicy.Policy
}

func NewCommand(tenantID, projectID string, input gateinput.Input) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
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

func (c Command) TenantID() string              { return c.tenantID }
func (c Command) ProjectID() string             { return c.projectID }
func (c Command) GatePolicy() gatepolicy.Policy { return c.gatePolicy }
