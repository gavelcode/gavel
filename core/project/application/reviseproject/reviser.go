package reviseproject

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/application/event"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/repositories"
)

const maxAttempts = 3

type Change func(project *projectagg.Project, now time.Time) (bool, error)

type Revision struct {
	Events []event.Event
}

type Reviser struct {
	projects repositories.ProjectRepository
}

func NewReviser(projects repositories.ProjectRepository) *Reviser {
	if projects == nil {
		panic("reviseproject: projects repository must not be nil")
	}
	return &Reviser{projects: projects}
}

func (r *Reviser) Revise(ctx context.Context, tenantID tenant.TenantID, target Target, change Change) (Revision, error) {
	var lastConflict error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		project, err := r.find(ctx, tenantID, target)
		if err != nil {
			return Revision{}, fmt.Errorf("load project: %w", err)
		}

		changed, err := change(&project, time.Now().UTC())
		if err != nil {
			return Revision{}, err
		}
		if !changed {
			return Revision{}, nil
		}

		events := project.Events()
		project.ClearEvents()

		err = r.projects.Save(ctx, project)
		if err == nil {
			return Revision{Events: event.EventsFromDomain(events)}, nil
		}
		if !errors.Is(err, projectagg.ErrConcurrentUpdate) {
			return Revision{}, fmt.Errorf("save project: %w", err)
		}
		lastConflict = err
	}
	return Revision{}, fmt.Errorf("save project: %w", lastConflict)
}

func (r *Reviser) find(ctx context.Context, tenantID tenant.TenantID, target Target) (projectagg.Project, error) {
	if !target.Key().IsZero() {
		project, err := r.projects.FindByKey(ctx, tenantID, target.Key())
		if err != nil {
			return projectagg.Project{}, fmt.Errorf("find project by key: %w", err)
		}
		return project, nil
	}
	project, err := r.projects.FindByID(ctx, tenantID, target.ID())
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("find project by id: %w", err)
	}
	return project, nil
}
