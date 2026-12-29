package gavelspace

import (
	"fmt"
	"slices"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/event"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

type Gavelspace struct {
	id       gavelspacevo.GavelspaceID
	tenantID tenant.TenantID
	projects []projectvo.ProjectID
	version  int
	events   []event.DomainEvent
}

func NewGavelspace(tenantID tenant.TenantID, gavelspaceID gavelspacevo.GavelspaceID, createdAt time.Time) (Gavelspace, error) {
	if tenantID.IsZero() {
		return Gavelspace{}, fmt.Errorf("%w: tenantID must not be zero", gavelspacevo.ErrInvalidGavelspace)
	}
	if gavelspaceID.IsZero() {
		return Gavelspace{}, fmt.Errorf("%w: gavelspace name must not be empty", gavelspacevo.ErrInvalidGavelspace)
	}
	return Gavelspace{
		id:       gavelspaceID,
		tenantID: tenantID,
		events:   []event.DomainEvent{NewCreated(gavelspaceID, createdAt)},
	}, nil
}

func ReconstituteGavelspace(gavelspaceID gavelspacevo.GavelspaceID, tenantID tenant.TenantID, projects []projectvo.ProjectID, version int) (Gavelspace, error) {
	if gavelspaceID.IsZero() {
		return Gavelspace{}, fmt.Errorf("%w: a stored gavelspace must have an id", gavelspacevo.ErrInvalidGavelspace)
	}
	if tenantID.IsZero() {
		return Gavelspace{}, fmt.Errorf("%w: a stored gavelspace must belong to a tenant", gavelspacevo.ErrInvalidGavelspace)
	}
	if version < 1 {
		return Gavelspace{}, fmt.Errorf("%w: a stored gavelspace has a version of at least 1, got %d", gavelspacevo.ErrInvalidGavelspace, version)
	}
	seen := make(map[string]bool, len(projects))
	for _, project := range projects {
		if project.IsZero() {
			return Gavelspace{}, fmt.Errorf("%w: a stored gavelspace has a project without id", gavelspacevo.ErrInvalidGavelspace)
		}
		if seen[project.String()] {
			return Gavelspace{}, fmt.Errorf("%w: project %s is twice in a stored gavelspace", gavelspacevo.ErrInvalidGavelspace, project)
		}
		seen[project.String()] = true
	}
	return Gavelspace{id: gavelspaceID, tenantID: tenantID, projects: slices.Clone(projects), version: version}, nil
}

func (g *Gavelspace) ID() gavelspacevo.GavelspaceID { return g.id }
func (g *Gavelspace) TenantID() tenant.TenantID     { return g.tenantID }
func (g *Gavelspace) Version() int                  { return g.version }

func (g *Gavelspace) Projects() []projectvo.ProjectID {
	return slices.Clone(g.projects)
}

func (g *Gavelspace) Register(project projectvo.ProjectID, occurredAt time.Time) error {
	if project.IsZero() {
		return fmt.Errorf("%w: project id must not be zero", gavelspacevo.ErrInvalidGavelspace)
	}
	if g.has(project) {
		return fmt.Errorf("%w: %s", ErrProjectAlreadyRegistered, project)
	}
	g.projects = append(slices.Clone(g.projects), project)
	g.events = append(g.events, NewProjectAdded(g.id, project, occurredAt))
	return nil
}

func (g *Gavelspace) Adopt(projects []projectvo.ProjectID, occurredAt time.Time) ([]projectvo.ProjectID, error) {
	for _, project := range projects {
		if project.IsZero() {
			return nil, fmt.Errorf("%w: project id must not be zero", gavelspacevo.ErrInvalidGavelspace)
		}
	}
	var added []projectvo.ProjectID
	for _, project := range projects {
		if g.has(project) {
			continue
		}
		g.projects = append(slices.Clone(g.projects), project)
		g.events = append(g.events, NewProjectAdded(g.id, project, occurredAt))
		added = append(added, project)
	}
	return added, nil
}

func (g *Gavelspace) Remove(project projectvo.ProjectID, occurredAt time.Time) error {
	index := slices.IndexFunc(g.projects, project.Equal)
	if index < 0 {
		return fmt.Errorf("%w: %s", ErrProjectNotRegistered, project)
	}
	g.projects = slices.Delete(slices.Clone(g.projects), index, index+1)
	g.events = append(g.events, NewProjectRemoved(g.id, project, occurredAt))
	return nil
}

func (g *Gavelspace) has(project projectvo.ProjectID) bool {
	return slices.ContainsFunc(g.projects, project.Equal)
}

func (g *Gavelspace) Events() []event.DomainEvent {
	return slices.Clone(g.events)
}

func (g *Gavelspace) ClearEvents() {
	g.events = nil
}
