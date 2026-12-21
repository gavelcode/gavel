package loadgavelspace

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

type Finder interface {
	LoadFromConfig(configPath string) (gavelspaceagg.Gavelspace, []projectagg.Project, error)
}
