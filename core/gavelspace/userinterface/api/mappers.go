package api

import (
	gsget "github.com/usegavel/gavel/core/gavelspace/application/get"
	gslist "github.com/usegavel/gavel/core/gavelspace/application/list"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func gavelspaceFromSummary(s gslist.GavelspaceSummary) gen.Gavelspace {
	return gen.Gavelspace{
		Name:         s.Name,
		ProjectCount: int32(s.ProjectCount),
		CreatedAt:    s.CreatedAt,
	}
}

func projectRefFromView(view gsget.ProjectRefView) gen.GavelspaceProject {
	return gen.GavelspaceProject{
		Id:            httpx.ParseUUIDOrZero(view.ID),
		Key:           view.Key,
		Name:          view.Name,
		DefaultBranch: view.DefaultBranch,
		LatestVerdict: view.LatestVerdict,
	}
}
