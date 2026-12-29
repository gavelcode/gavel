package reviseproject

import (
	"fmt"

	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Target struct {
	id  valueobjects.ProjectID
	key valueobjects.Key
}

func ByID(id valueobjects.ProjectID) Target { return Target{id: id} }

func ByKey(key valueobjects.Key) Target { return Target{key: key} }

func (t Target) ID() valueobjects.ProjectID { return t.id }

func (t Target) Key() valueobjects.Key { return t.key }

func ByKeyText(raw string) (Target, error) {
	key, err := valueobjects.NewKey(raw)
	if err != nil {
		return Target{}, fmt.Errorf("%w: %q is not a project key: %w", projectagg.ErrProjectNotFound, raw, err)
	}
	return ByKey(key), nil
}
