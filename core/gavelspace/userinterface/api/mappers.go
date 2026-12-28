package api

import (
	"errors"

	gsdeclare "github.com/usegavel/gavel/core/gavelspace/application/declare"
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

const takenAdvice = ": take it out of there first, or rename this one in gavel.yaml"

func adviseOnTaken(err error, reason string) string {
	if errors.Is(err, gsdeclare.ErrProjectInAnotherGavelspace) {
		return reason + takenAdvice
	}
	return reason
}
