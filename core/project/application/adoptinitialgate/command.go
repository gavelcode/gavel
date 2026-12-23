package adoptinitialgate

import (
	"fmt"

	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

type Command struct {
	revision updatequalitygate.Command
}

func NewCommand(tenantID, projectID string, input updatequalitygate.Input) (Command, error) {
	revision, err := updatequalitygate.NewCommand(tenantID, projectID, input)
	if err != nil {
		return Command{}, fmt.Errorf("initial quality gate: %w", err)
	}
	return Command{revision: revision}, nil
}

func (c Command) TenantID() string              { return c.revision.TenantID() }
func (c Command) ProjectID() string             { return c.revision.ProjectID() }
func (c Command) GatePolicy() gatepolicy.Policy { return c.revision.GatePolicy() }
