package revisegavelspace

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/application/event"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

const MaxAttempts = 30

type Change func(gavelspace *gavelspaceagg.Gavelspace, now time.Time) (bool, error)

type Revision struct {
	Created bool
	Events  []event.Event
}

type Reviser struct {
	gavelspaces repositories.GavelspaceRepository
}

func NewReviser(gavelspaces repositories.GavelspaceRepository) *Reviser {
	if gavelspaces == nil {
		panic("revisegavelspace: gavelspaces repository must not be nil")
	}
	return &Reviser{gavelspaces: gavelspaces}
}

func (r *Reviser) Revise(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID, change Change) (Revision, error) {
	return r.revise(ctx, tenantID, name, change, false)
}

func (r *Reviser) ReviseOrCreate(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID, change Change) (Revision, error) {
	return r.revise(ctx, tenantID, name, change, true)
}

func (r *Reviser) revise(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID, change Change, createWhenMissing bool) (Revision, error) {
	var lastConflict error
	for attempt := 0; attempt < MaxAttempts; attempt++ {
		now := time.Now().UTC()
		created := false
		gavelspace, err := r.gavelspaces.FindByName(ctx, tenantID, name)
		if errors.Is(err, gavelspaceagg.ErrGavelspaceNotFound) && createWhenMissing {
			gavelspace, err = gavelspaceagg.NewGavelspace(tenantID, name, now)
			created = true
		}
		if err != nil {
			return Revision{}, fmt.Errorf("load gavelspace: %w", err)
		}

		changed, err := change(&gavelspace, now)
		if err != nil {
			return Revision{}, err
		}
		if !changed && !created {
			return Revision{}, nil
		}

		events := gavelspace.Events()
		gavelspace.ClearEvents()

		err = r.gavelspaces.Save(ctx, gavelspace)
		if err == nil {
			return Revision{Created: created, Events: event.EventsFromDomain(events)}, nil
		}
		if !errors.Is(err, gavelspaceagg.ErrConcurrentUpdate) && (!created || !errors.Is(err, gavelspaceagg.ErrNameTaken)) {
			return Revision{}, fmt.Errorf("save gavelspace: %w", err)
		}
		lastConflict = err
	}
	return Revision{}, fmt.Errorf("save gavelspace: %w", lastConflict)
}
