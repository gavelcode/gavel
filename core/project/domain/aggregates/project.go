package aggregates

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/shared/domain/event"
)

const initialDefaultBranch = "main"

type Project struct {
	id                 valueobjects.ProjectID
	tenantID           tenant.TenantID
	key                valueobjects.Key
	name               valueobjects.Name
	scope              valueobjects.Scope
	tooling            valueobjects.Tooling
	defaultBranch      valueobjects.Branch
	gatePolicy         gatepolicy.Policy
	architecturePolicy *archpolicy.Policy
	version            int
	events             []event.DomainEvent
}

func NewProject(tenantID tenant.TenantID, key valueobjects.Key, name valueobjects.Name, targetPattern valueobjects.TargetPattern) (Project, error) {
	if tenantID.IsZero() {
		return Project{}, fmt.Errorf("%w: tenantID must not be zero", valueobjects.ErrInvalidProject)
	}
	if key.IsZero() {
		return Project{}, fmt.Errorf("%w: key must not be empty", valueobjects.ErrInvalidProject)
	}
	if name.IsZero() {
		return Project{}, fmt.Errorf("%w: name must not be empty", valueobjects.ErrInvalidProject)
	}
	scope, err := valueobjects.NewScope(targetPattern, nil)
	if err != nil {
		return Project{}, err
	}
	branch, err := valueobjects.NewBranch(initialDefaultBranch)
	if err != nil {
		return Project{}, fmt.Errorf("default branch: %w", err)
	}
	return Project{
		id:            valueobjects.NewProjectID(uuid.New()),
		tenantID:      tenantID,
		key:           key,
		name:          name,
		scope:         scope,
		defaultBranch: branch,
	}, nil
}

func ReconstituteProject(
	projectID valueobjects.ProjectID, tenantID tenant.TenantID, key, name, branch string,
	scope valueobjects.Scope, tooling valueobjects.Tooling,
	gatePolicy gatepolicy.Policy,
	architecturePolicy *archpolicy.Policy,
	version int,
) (Project, error) {
	if projectID.IsZero() {
		return Project{}, fmt.Errorf("%w: a stored project must have an id", valueobjects.ErrInvalidProject)
	}
	if tenantID.IsZero() {
		return Project{}, fmt.Errorf("%w: a stored project must belong to a tenant", valueobjects.ErrInvalidProject)
	}
	keyVO, err := valueobjects.NewKey(key)
	if err != nil {
		return Project{}, err
	}
	nameVO, err := valueobjects.NewName(name)
	if err != nil {
		return Project{}, err
	}
	if scope.Pattern().IsZero() {
		return Project{}, fmt.Errorf("%w: scope must have a target pattern", valueobjects.ErrInvalidProject)
	}
	branchVO, err := valueobjects.NewBranch(branch)
	if err != nil {
		return Project{}, fmt.Errorf("default branch: %w", err)
	}
	if version < 1 {
		return Project{}, fmt.Errorf("%w: a stored project has a version of at least 1, got %d", valueobjects.ErrInvalidProject, version)
	}
	return Project{
		id:                 projectID,
		tenantID:           tenantID,
		key:                keyVO,
		name:               nameVO,
		scope:              scope,
		tooling:            tooling,
		defaultBranch:      branchVO,
		gatePolicy:         gatePolicy,
		architecturePolicy: architecturePolicy,
		version:            version,
	}, nil
}

func (p *Project) Retarget(pattern valueobjects.TargetPattern, occurredAt time.Time) error {
	retargeted, err := p.scope.Retarget(pattern)
	if err != nil {
		return err
	}
	p.scope = retargeted
	p.events = append(p.events, NewTargetPatternUpdated(p.id, occurredAt))
	return nil
}

func (p *Project) Rescope(scope valueobjects.Scope, occurredAt time.Time) error {
	if scope.Pattern().IsZero() {
		return fmt.Errorf("%w: scope must have a target pattern", valueobjects.ErrInvalidProject)
	}
	p.scope = scope
	p.events = append(p.events, NewScopeUpdated(p.id, occurredAt))
	return nil
}

func (p *Project) Equip(tooling valueobjects.Tooling, occurredAt time.Time) {
	p.tooling = tooling
	p.events = append(p.events, NewToolingUpdated(p.id, occurredAt))
}

func (p *Project) AdoptLanguages(languages []language.Language, occurredAt time.Time) bool {
	adopted := p.tooling.ForLanguages(languages)
	if sameLanguages(p.tooling.Languages(), adopted.Languages()) {
		return false
	}
	p.tooling = adopted
	p.events = append(p.events, NewLanguagesUpdated(p.id, occurredAt))
	return true
}

func sameLanguages(current, adopted []language.Language) bool {
	if len(current) != len(adopted) {
		return false
	}
	for _, candidate := range adopted {
		if !slices.ContainsFunc(current, candidate.Equal) {
			return false
		}
	}
	return true
}

func (p *Project) EnforceGate(policy gatepolicy.Policy, occurredAt time.Time) bool {
	if p.gatePolicy.Equal(policy) {
		return false
	}
	p.gatePolicy = policy
	p.events = append(p.events, NewQualityGateUpdated(p.id, occurredAt))
	return true
}

func (p *Project) AdoptInitialGate(policy gatepolicy.Policy, occurredAt time.Time) error {
	if len(p.gatePolicy.Rules()) > 0 {
		return ErrGateAlreadySet
	}
	p.EnforceGate(policy, occurredAt)
	return nil
}

func (p *Project) FollowDefaultBranch(branch valueobjects.Branch, occurredAt time.Time) (bool, error) {
	if branch.IsZero() {
		return false, fmt.Errorf("%w: branch must not be empty", valueobjects.ErrInvalidProject)
	}
	if p.defaultBranch.Equal(branch) {
		return false, nil
	}
	p.defaultBranch = branch
	p.events = append(p.events, NewDefaultBranchChanged(p.id, occurredAt))
	return true, nil
}

func (p *Project) EnforceArchitecture(policy archpolicy.Policy, occurredAt time.Time) {
	p.architecturePolicy = &policy
	p.events = append(p.events, NewArchitecturePolicyUpdated(p.id, occurredAt))
}

func (p Project) Scope() valueobjects.Scope { return p.scope }

func (p Project) Tooling() valueobjects.Tooling { return p.tooling }

func (p Project) ToolSelection() map[string][]string { return p.tooling.Selection() }

func (p Project) Bridges() []valueobjects.Bridge { return p.tooling.Bridges() }

func (p Project) Languages() []language.Language { return p.tooling.Languages() }

func (p Project) TargetPattern() string { return p.scope.Pattern().String() }

func (p Project) ExcludePatterns() []string {
	excludes := p.scope.Excludes()
	patterns := make([]string, len(excludes))
	for index, exclude := range excludes {
		patterns[index] = exclude.String()
	}
	return patterns
}

func (p Project) Version() int { return p.version }

func (p Project) ID() valueobjects.ProjectID {
	return p.id
}

func (p Project) TenantID() tenant.TenantID {
	return p.tenantID
}

func (p Project) Key() string {
	return p.key.String()
}

func (p Project) Name() string {
	return p.name.String()
}

func (p Project) DefaultBranch() string {
	return p.defaultBranch.String()
}

func (p Project) GatePolicy() gatepolicy.Policy {
	return p.gatePolicy
}

func (p Project) Policy() *archpolicy.Policy {
	if p.architecturePolicy == nil {
		return nil
	}
	cp := *p.architecturePolicy
	return &cp
}

func (p Project) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(p.events))
	copy(copied, p.events)
	return copied
}

func (p *Project) ClearEvents() {
	p.events = nil
}
