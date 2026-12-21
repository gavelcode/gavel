package loadgavelspace

import (
	projectmodel "github.com/usegavel/gavel/core/domain/project/model"
	gavelspacemodel "github.com/usegavel/gavel/core/gavelspace/domain/model"
)

type Finder interface {
	LoadFromConfig(configPath string) (gavelspacemodel.Gavelspace, []projectmodel.Project, error)
}
