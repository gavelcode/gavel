package registerdeclared

import (
	"fmt"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
)

type Command struct {
	view     loadgavelspace.WorkspaceView
	declared []declaredproject.Project
}

func NewCommand(loaded loadgavelspace.Result) (Command, error) {
	if strings.TrimSpace(loaded.View.TenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenant must not be empty", ErrInvalidCommand)
	}
	if len(loaded.Declared) != len(loaded.View.Projects) {
		return Command{}, fmt.Errorf("%w: %d declared projects for %d projects in the view", ErrInvalidCommand, len(loaded.Declared), len(loaded.View.Projects))
	}
	for index, declared := range loaded.Declared {
		if declared.Name() != loaded.View.Projects[index].Name {
			return Command{}, fmt.Errorf("%w: projects[%d] is %q in the view and %q declared", ErrInvalidCommand, index, loaded.View.Projects[index].Name, declared.Name())
		}
	}
	return Command{view: loaded.View, declared: slices.Clone(loaded.Declared)}, nil
}

func (c Command) View() loadgavelspace.WorkspaceView {
	view := c.view
	view.Projects = slices.Clone(c.view.Projects)
	return view
}

func (c Command) Declared() []declaredproject.Project { return slices.Clone(c.declared) }
