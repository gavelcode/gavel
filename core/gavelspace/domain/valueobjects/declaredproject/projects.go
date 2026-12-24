package declaredproject

import (
	"fmt"
	"slices"

	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
)

type Projects struct {
	list []Project
}

func (p Projects) Add(project Project) (Projects, error) {
	for index, declared := range p.list {
		if key := project.Key(); key != "" && key == declared.Key() {
			return Projects{}, fmt.Errorf("gives the key %q already given by projects[%d] %q", key, index, declared.Name())
		}
		if project.Pattern().String() == declared.Pattern().String() {
			return Projects{}, fmt.Errorf("%w: %s", gavelspacevo.ErrDuplicateTargetPattern, project.Pattern().String())
		}
	}
	return Projects{list: append(slices.Clone(p.list), project)}, nil
}

func (p Projects) List() []Project { return slices.Clone(p.list) }
