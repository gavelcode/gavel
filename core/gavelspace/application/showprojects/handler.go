package showprojects

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/gavelspace/application/openworkspace"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Opener interface {
	Execute(ctx context.Context, query openworkspace.Query) (openworkspace.Result, error)
}

type Baselines interface {
	CountsOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (Counts, error)
}

type Handler struct {
	opener    Opener
	baselines Baselines
}

func NewHandler(opener Opener, baselines Baselines) *Handler {
	if opener == nil {
		panic("showprojects: opener must not be nil")
	}
	if baselines == nil {
		panic("showprojects: baselines must not be nil")
	}
	return &Handler{opener: opener, baselines: baselines}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	openQuery, err := openworkspace.NewQuery(query.Workspace(),
		openworkspace.WithConfigPath(query.ConfigPath()),
		openworkspace.WithServer(query.ServerAddress(), query.ServerToken()),
	)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInvalidQuery, err)
	}
	opened, err := h.opener.Execute(ctx, openQuery)
	if err != nil {
		return Result{}, fmt.Errorf("open the workspace: %w", err)
	}

	tenantID, err := tenant.ParseTenantID(opened.View.TenantID)
	if err != nil {
		return Result{}, fmt.Errorf("read the tenant of the workspace: %w", err)
	}
	projects := make([]Project, 0, len(opened.View.Projects))
	for _, project := range opened.View.Projects {
		projectID, err := projectvo.ParseProjectID(project.ID)
		if err != nil {
			return Result{}, fmt.Errorf("read the id of project %s: %w", project.Name, err)
		}
		projects = append(projects, Project{Project: project, Baseline: h.baselineOf(ctx, tenantID, projectID)})
	}
	return Result{View: opened.View, Projects: projects}, nil
}

func (h *Handler) baselineOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) Baseline {
	counts, err := h.baselines.CountsOf(ctx, tenantID, projectID)
	if err != nil {
		return Baseline{Unreadable: err.Error()}
	}
	return Baseline{Counts: counts}
}
