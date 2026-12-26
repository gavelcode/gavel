package registerdeclared

import (
	"fmt"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Command struct {
	tenantID tenant.TenantID
	view     loadgavelspace.WorkspaceView
	declared []declaredproject.Project
}

func NewCommand(loaded loadgavelspace.Result) (Command, error) {
	if strings.TrimSpace(loaded.View.TenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenant must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(loaded.View.TenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if len(loaded.Declared) != len(loaded.View.Projects) {
		return Command{}, fmt.Errorf("%w: %d declared projects for %d projects in the view", ErrInvalidCommand, len(loaded.Declared), len(loaded.View.Projects))
	}
	for index, declared := range loaded.Declared {
		if declared.Name() != loaded.View.Projects[index].Name {
			return Command{}, fmt.Errorf("%w: projects[%d] is %q in the view and %q declared", ErrInvalidCommand, index, loaded.View.Projects[index].Name, declared.Name())
		}
	}
	return Command{tenantID: tenantID, view: loaded.View, declared: slices.Clone(loaded.Declared)}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }

func (c Command) View() loadgavelspace.WorkspaceView {
	view := c.view
	view.Projects = slices.Clone(c.view.Projects)
	return view
}

func (c Command) Declared() []declaredproject.Project { return slices.Clone(c.declared) }
