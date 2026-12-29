package api

import (
	"errors"
	"regexp"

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
		Id:             httpx.ParseUUIDOrZero(view.ID),
		Key:            view.Key,
		Name:           view.Name,
		DefaultBranch:  view.DefaultBranch,
		AnalysedBranch: nonEmpty(view.AnalysedBranch),
		LatestVerdict:  view.LatestVerdict,
		JudgedByGate:   view.JudgedByGate,
	}
}

var projectIDInText = regexp.MustCompile(`the project [0-9a-fA-F-]{36}`)

func adviseOnTaken(err error, reason string) string {
	if errors.Is(err, gsdeclare.ErrProjectInAnotherGavelspace) {
		return projectIDInText.ReplaceAllString(reason, "that project")
	}
	return reason
}

func nonEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
