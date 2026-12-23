package reviseproject

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/application/event"
)

const maxAttempts = 3

type Change func(project *aggregates.Project, now time.Time) (bool, error)

type Revision struct {
	Changed bool
	Events  []event.Event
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

func (r *Reviser) Revise(ctx context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID, change Change) (Revision, error) {
	var lastConflict error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		project, err := r.projects.FindByID(ctx, tenantID, projectID)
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
			return Revision{Changed: true, Events: event.EventsFromDomain(events)}, nil
		}
		if !errors.Is(err, aggregates.ErrConcurrentUpdate) {
			return Revision{}, fmt.Errorf("save project: %w", err)
		}
		lastConflict = err
	}
	return Revision{}, fmt.Errorf("save project: %w", lastConflict)
}
