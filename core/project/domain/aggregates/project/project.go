package project

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/event"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

const initialDefaultBranch = "main"

type Project struct {
	id             valueobjects.ProjectID
	tenantID       tenant.TenantID
	key            valueobjects.Key
	name           valueobjects.Name
	targetPattern  valueobjects.TargetPattern
	defaultBranch  valueobjects.Branch
	formerBranches []valueobjects.Branch
	languages      []language.Language
	gatePolicy     gatepolicy.Policy
	gateDecided    bool
	version        int
	events         []event.DomainEvent
}

type Option func(*Project) error

func FollowingBranch(branch valueobjects.Branch) Option {
	return func(p *Project) error {
		if branch.IsZero() {
			return fmt.Errorf("%w: branch must not be empty", valueobjects.ErrInvalidProject)
		}
		p.defaultBranch = branch
		return nil
	}
}

func NewProject(tenantID tenant.TenantID, key valueobjects.Key, name valueobjects.Name, targetPattern valueobjects.TargetPattern, registeredAt time.Time, opts ...Option) (Project, error) {
	if tenantID.IsZero() {
		return Project{}, fmt.Errorf("%w: tenantID must not be zero", valueobjects.ErrInvalidProject)
	}
	if key.IsZero() {
		return Project{}, fmt.Errorf("%w: key must not be empty", valueobjects.ErrInvalidProject)
	}
	if name.IsZero() {
		return Project{}, fmt.Errorf("%w: name must not be empty", valueobjects.ErrInvalidProject)
	}
	if targetPattern.IsZero() {
		return Project{}, fmt.Errorf("%w: target_pattern must not be empty", valueobjects.ErrInvalidProject)
	}
	if registeredAt.IsZero() {
		return Project{}, fmt.Errorf("%w: registeredAt must not be zero", valueobjects.ErrInvalidProject)
	}
	branch, err := valueobjects.NewBranch(initialDefaultBranch)
	if err != nil {
		return Project{}, fmt.Errorf("default branch: %w", err)
	}
	project := Project{
		id:            valueobjects.NewProjectID(uuid.New()),
		tenantID:      tenantID,
		key:           key,
		name:          name,
		targetPattern: targetPattern,
		defaultBranch: branch,
	}
	for _, opt := range opts {
		if err := opt(&project); err != nil {
			return Project{}, err
		}
	}
	project.events = append(project.events, NewRegistered(project.id, project.tenantID, project.key, registeredAt))
	return project, nil
}

func ReconstituteProject(
	projectID valueobjects.ProjectID, tenantID tenant.TenantID,
	key valueobjects.Key, name valueobjects.Name, branch valueobjects.Branch,
	targetPattern valueobjects.TargetPattern, languages []language.Language,
	gatePolicy gatepolicy.Policy, gateDecided bool, formerDefaultBranches []valueobjects.Branch,
	version int,
) (Project, error) {
	if projectID.IsZero() {
		return Project{}, fmt.Errorf("%w: a stored project must have an id", valueobjects.ErrInvalidProject)
	}
	if tenantID.IsZero() {
		return Project{}, fmt.Errorf("%w: a stored project must belong to a tenant", valueobjects.ErrInvalidProject)
	}
	if key.IsZero() {
		return Project{}, fmt.Errorf("%w: a stored project must have a key", valueobjects.ErrInvalidProject)
	}
	if name.IsZero() {
		return Project{}, fmt.Errorf("%w: a stored project must have a name", valueobjects.ErrInvalidProject)
	}
	if targetPattern.IsZero() {
		return Project{}, fmt.Errorf("%w: a stored project must have a target pattern", valueobjects.ErrInvalidProject)
	}
	if branch.IsZero() {
		return Project{}, fmt.Errorf("%w: a stored project must have a default branch", valueobjects.ErrInvalidProject)
	}
	if err := checkFormerBranches(formerDefaultBranches, branch); err != nil {
		return Project{}, err
	}
	if slices.ContainsFunc(languages, language.Language.IsZero) {
		return Project{}, fmt.Errorf("%w: a stored language must not be empty", valueobjects.ErrInvalidProject)
	}
	if version < 1 {
		return Project{}, fmt.Errorf("%w: a stored project has a version of at least 1, got %d", valueobjects.ErrInvalidProject, version)
	}
	return Project{
		id:             projectID,
		tenantID:       tenantID,
		key:            key,
		name:           name,
		targetPattern:  targetPattern,
		defaultBranch:  branch,
		formerBranches: slices.Clone(formerDefaultBranches),
		languages:      distinctLanguages(languages),
		gatePolicy:     gatePolicy,
		gateDecided:    gatePolicy.GateDecided(gateDecided),
		version:        version,
	}, nil
}

func (p *Project) AdoptLanguages(languages []language.Language, occurredAt time.Time) (bool, error) {
	if occurredAt.IsZero() {
		return false, errNoMoment
	}
	if slices.ContainsFunc(languages, language.Language.IsZero) {
		return false, fmt.Errorf("%w: a language must not be empty", valueobjects.ErrInvalidProject)
	}
	adopted := distinctLanguages(languages)
	if sameLanguages(p.languages, adopted) {
		return false, nil
	}
	p.languages = adopted
	p.events = append(p.events, NewLanguagesUpdated(p.id, occurredAt))
	return true, nil
}

func (p *Project) EnforceGate(policy gatepolicy.Policy, occurredAt time.Time) (bool, error) {
	if occurredAt.IsZero() {
		return false, errNoMoment
	}
	decided := !p.gateDecided
	p.gateDecided = true
	if p.gatePolicy.Equal(policy) {
		return decided, nil
	}
	p.gatePolicy = policy
	p.events = append(p.events, NewQualityGateUpdated(p.id, occurredAt))
	return true, nil
}

func (p *Project) AdoptInitialGate(policy gatepolicy.Policy, occurredAt time.Time) error {
	if len(policy.Rules()) == 0 {
		return fmt.Errorf("%w: an initial gate needs at least one rule", valueobjects.ErrInvalidProject)
	}
	if occurredAt.IsZero() {
		return errNoMoment
	}
	if p.gateDecided {
		return ErrGateAlreadySet
	}
	if _, err := p.EnforceGate(policy, occurredAt); err != nil {
		return fmt.Errorf("enforce the initial gate: %w", err)
	}
	return nil
}

type Part int

const (
	PartQualityGate Part = iota + 1
	PartLanguages
	PartDefaultBranch
)

func (p Project) PartDiffersFrom(other Project, part Part) bool {
	switch part {
	case PartQualityGate:
		return p.gateDecided != other.gateDecided || !p.gatePolicy.Equal(other.gatePolicy)
	case PartLanguages:
		return !sameLanguages(p.languages, other.languages)
	case PartDefaultBranch:
		return !p.defaultBranch.Equal(other.defaultBranch)
	}
	return false
}

func (p Project) GateDecided() bool { return p.gateDecided }

func (p *Project) FollowDefaultBranch(branch valueobjects.Branch, occurredAt time.Time) (bool, error) {
	if branch.IsZero() {
		return false, fmt.Errorf("%w: branch must not be empty", valueobjects.ErrInvalidProject)
	}
	if occurredAt.IsZero() {
		return false, errNoMoment
	}
	if p.defaultBranch.Equal(branch) {
		return false, nil
	}
	former := []valueobjects.Branch{p.defaultBranch}
	for _, remembered := range p.formerBranches {
		if !remembered.Equal(branch) && !remembered.Equal(p.defaultBranch) {
			former = append(former, remembered)
		}
	}
	p.formerBranches = former
	p.defaultBranch = branch
	p.events = append(p.events, NewDefaultBranchChanged(p.id, occurredAt))
	return true, nil
}

func (p Project) FormerDefaultBranches() []valueobjects.Branch {
	return slices.Clone(p.formerBranches)
}

func (p Project) Languages() []language.Language {
	copied := make([]language.Language, len(p.languages))
	copy(copied, p.languages)
	return copied
}

func (p Project) Pattern() valueobjects.TargetPattern { return p.targetPattern }

func (p Project) Version() int { return p.version }

func (p Project) ID() valueobjects.ProjectID {
	return p.id
}

func (p Project) TenantID() tenant.TenantID {
	return p.tenantID
}

func (p Project) Key() valueobjects.Key {
	return p.key
}

func (p Project) Name() valueobjects.Name {
	return p.name
}

func (p Project) DefaultBranch() valueobjects.Branch {
	return p.defaultBranch
}

func (p Project) GatePolicy() gatepolicy.Policy {
	return p.gatePolicy
}

func (p Project) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(p.events))
	copy(copied, p.events)
	return copied
}

func (p *Project) ClearEvents() {
	p.events = nil
}

func distinctLanguages(languages []language.Language) []language.Language {
	distinct := make([]language.Language, 0, len(languages))
	seen := make(map[language.Language]struct{}, len(languages))
	for _, candidate := range languages {
		if _, repeated := seen[candidate]; !repeated {
			seen[candidate] = struct{}{}
			distinct = append(distinct, candidate)
		}
	}
	return distinct
}

func sameLanguages(current, adopted []language.Language) bool {
	if len(current) != len(adopted) {
		return false
	}
	known := make(map[language.Language]struct{}, len(current))
	for _, candidate := range current {
		known[candidate] = struct{}{}
	}
	for _, candidate := range adopted {
		if _, found := known[candidate]; !found {
			return false
		}
	}
	return true
}

func checkFormerBranches(former []valueobjects.Branch, current valueobjects.Branch) error {
	for index, candidate := range former {
		if candidate.IsZero() {
			return fmt.Errorf("%w: a stored former default branch must not be empty", valueobjects.ErrInvalidProject)
		}
		if candidate.Equal(current) {
			return fmt.Errorf("%w: the default branch %s is also listed as a former one", valueobjects.ErrInvalidProject, current)
		}
		if slices.ContainsFunc(former[:index], candidate.Equal) {
			return fmt.Errorf("%w: former default branch %s is listed twice", valueobjects.ErrInvalidProject, candidate)
		}
	}
	return nil
}
