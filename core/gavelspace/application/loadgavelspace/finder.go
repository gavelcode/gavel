package loadgavelspace

import (
	gavelspacemodel "github.com/usegavel/gavel/core/gavelspace/domain/model"
	projectmodel "github.com/usegavel/gavel/core/project/domain/model"
)

type Finder interface {
	LoadFromConfig(configPath string) (gavelspacemodel.Gavelspace, []projectmodel.Project, error)
}
