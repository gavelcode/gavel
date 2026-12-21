package updatequalitygate

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

type Command struct {
	tenantID   string
	projectID  string
	gatePolicy gatepolicy.Policy
}

func NewCommand(tenantID, projectID string, input Input) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	gatePolicy, err := toPolicy(input)
	if err != nil {
		return Command{}, fmt.Errorf("%w: %s", ErrInvalidCommand, err.Error())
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
