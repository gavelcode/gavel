package create

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/platform/application/event"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	projects repositories.ProjectRepository
}

func NewHandler(projects repositories.ProjectRepository) *Handler {
	if projects == nil {
		panic("create: projects repository must not be nil")
	}
	return &Handler{projects: projects}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	project, err := born(cmd)
	if err != nil {
		return Result{}, err
	}

	events := project.Events()
	project.ClearEvents()

	if err := h.projects.Save(ctx, project); err != nil {
		return Result{}, fmt.Errorf("save project: %w", err)
	}

	return Result{
		ProjectID: project.ID().String(),
		Events:    event.EventsFromDomain(events),
	}, nil
}

func born(cmd Command) (projectagg.Project, error) {
	key, err := valueobjects.NewKey(cmd.Key())
	if err != nil {
		return projectagg.Project{}, refused(FieldKey, err)
	}
	name, err := valueobjects.NewName(cmd.Name())
	if err != nil {
		return projectagg.Project{}, refused(FieldName, err)
	}
	targetPattern := valueobjects.WholeRepository()
	if requested := cmd.TargetPattern(); requested != "" {
		targetPattern, err = valueobjects.NewTargetPattern(requested)
		if err != nil {
			return projectagg.Project{}, refused(FieldTargetPattern, err)
		}
	}

	var opts []projectagg.Option
	if requested := cmd.DefaultBranch(); requested != "" {
		branch, err := valueobjects.NewBranch(requested)
		if err != nil {
			return projectagg.Project{}, refused(FieldDefaultBranch, err)
		}
		opts = append(opts, projectagg.FollowingBranch(branch))
	}
	now := time.Now().UTC()
	project, err := projectagg.NewProject(cmd.TenantID(), key, name, targetPattern, now, opts...)
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("new project: %w", err)
	}

	if languages := cmd.Languages(); len(languages) > 0 {
		if _, err := project.AdoptLanguages(languages, now); err != nil {
			return projectagg.Project{}, fieldError(FieldLanguages, -1, err, fmt.Sprintf("adopt languages: %s", err))
		}
	}
	if gate := cmd.Gate(); len(gate.Rules()) > 0 {
		if err := project.AdoptInitialGate(gate, now); err != nil {
			return projectagg.Project{}, fieldError(FieldGate, -1, err, fmt.Sprintf("adopt gate: %s", err))
		}
	}
	return project, nil
}

func refused(field Field, err error) *FieldError {
	return fieldError(field, -1, err, fmt.Sprintf("new project: %s", err))
}
