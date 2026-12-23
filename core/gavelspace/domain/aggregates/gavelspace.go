package aggregates

import (
	"fmt"
	"time"

	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/event"
)

type Gavelspace struct {
	id           gavelspacevo.GavelspaceID
	tenantID     tenant.TenantID
	projects     []gavelspacevo.ProjectRef
	serverConfig gavelspacevo.ServerConfig
	bazelConfigs []string
	events       []event.DomainEvent
}

func NewGavelspace(tenantID tenant.TenantID, gavelspaceID gavelspacevo.GavelspaceID) (Gavelspace, error) {
	if tenantID.IsZero() {
		return Gavelspace{}, fmt.Errorf("%w: tenantID must not be zero", gavelspacevo.ErrInvalidGavelspace)
	}
	if gavelspaceID.IsZero() {
		return Gavelspace{}, fmt.Errorf("%w: gavelspace name must not be empty", gavelspacevo.ErrInvalidGavelspace)
	}
	return Gavelspace{id: gavelspaceID, tenantID: tenantID}, nil
}

func ReconstituteGavelspace(gavelspaceID gavelspacevo.GavelspaceID, tenantID tenant.TenantID, projects []gavelspacevo.ProjectRef) (Gavelspace, error) {
	if gavelspaceID.IsZero() {
		return Gavelspace{}, fmt.Errorf("%w: a stored gavelspace must have an id", gavelspacevo.ErrInvalidGavelspace)
	}
	if tenantID.IsZero() {
		return Gavelspace{}, fmt.Errorf("%w: a stored gavelspace must belong to a tenant", gavelspacevo.ErrInvalidGavelspace)
	}
	seen := make(map[string]bool, len(projects))
	for _, p := range projects {
		if seen[p.TargetPattern()] {
			return Gavelspace{}, fmt.Errorf("%w: %s", ErrDuplicateTargetPattern, p.TargetPattern())
		}
		seen[p.TargetPattern()] = true
	}
	copied := make([]gavelspacevo.ProjectRef, len(projects))
	copy(copied, projects)
	return Gavelspace{id: gavelspaceID, tenantID: tenantID, projects: copied}, nil
}

func (g *Gavelspace) ID() gavelspacevo.GavelspaceID           { return g.id }
func (g *Gavelspace) TenantID() tenant.TenantID               { return g.tenantID }
func (g *Gavelspace) ServerConfig() gavelspacevo.ServerConfig { return g.serverConfig }

func (g *Gavelspace) SetServerConfig(sc gavelspacevo.ServerConfig) { g.serverConfig = sc }

func (g *Gavelspace) BazelConfigs() []string {
	copied := make([]string, len(g.bazelConfigs))
	copy(copied, g.bazelConfigs)
	return copied
}

func (g *Gavelspace) SetBazelConfigs(configs []string) {
	copied := make([]string, len(configs))
	copy(copied, configs)
	g.bazelConfigs = copied
}

func (g *Gavelspace) Projects() []gavelspacevo.ProjectRef {
	copied := make([]gavelspacevo.ProjectRef, len(g.projects))
	copy(copied, g.projects)
	return copied
}

func (g *Gavelspace) AddProject(ref gavelspacevo.ProjectRef, occurredAt time.Time) error {
	for _, p := range g.projects {
		if p.TargetPattern() == ref.TargetPattern() {
			return fmt.Errorf("%w: %s", ErrDuplicateTargetPattern, ref.TargetPattern())
		}
	}
	g.projects = append(g.projects, ref)
	g.events = append(g.events, NewProjectAdded(g.id, ref.ID(), ref.Pattern(), occurredAt))
	return nil
}

func (g *Gavelspace) RemoveProject(projectID projectvo.ProjectID, occurredAt time.Time) error {
	for i, p := range g.projects {
		if p.ID().Equal(projectID) {
			g.projects = append(g.projects[:i], g.projects[i+1:]...)
			g.events = append(g.events, NewProjectRemoved(g.id, projectID, occurredAt))
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrProjectNotFound, projectID)
}

func (g *Gavelspace) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(g.events))
	copy(copied, g.events)
	return copied
}

func (g *Gavelspace) ClearEvents() {
	g.events = nil
}
