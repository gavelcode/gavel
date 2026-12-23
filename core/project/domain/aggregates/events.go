package aggregates

import (
	"time"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	EventNameQualityGateUpdated        = "project.quality_gate_updated"
	EventNameLanguagesUpdated          = "project.languages_updated"
	EventNameArchitecturePolicyUpdated = "project.architecture_policy_updated"
	EventNameTargetPatternUpdated      = "project.target_pattern_updated"
	EventNameScopeUpdated              = "project.scope_updated"
	EventNameToolingUpdated            = "project.tooling_updated"
	EventNameDefaultBranchChanged      = "project.default_branch_changed"
)

type QualityGateUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewQualityGateUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) QualityGateUpdated {
	return QualityGateUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e QualityGateUpdated) EventName() string                 { return EventNameQualityGateUpdated }
func (e QualityGateUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e QualityGateUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }

type LanguagesUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewLanguagesUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) LanguagesUpdated {
	return LanguagesUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e LanguagesUpdated) EventName() string                 { return EventNameLanguagesUpdated }
func (e LanguagesUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e LanguagesUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }

type ToolingUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewToolingUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) ToolingUpdated {
	return ToolingUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e ToolingUpdated) EventName() string                 { return EventNameToolingUpdated }
func (e ToolingUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e ToolingUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }

type TargetPatternUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewTargetPatternUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) TargetPatternUpdated {
	return TargetPatternUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e TargetPatternUpdated) EventName() string                 { return EventNameTargetPatternUpdated }
func (e TargetPatternUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e TargetPatternUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }

type ScopeUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewScopeUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) ScopeUpdated {
	return ScopeUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e ScopeUpdated) EventName() string                 { return EventNameScopeUpdated }
func (e ScopeUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e ScopeUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }

type ArchitecturePolicyUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewArchitecturePolicyUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) ArchitecturePolicyUpdated {
	return ArchitecturePolicyUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e ArchitecturePolicyUpdated) EventName() string                 { return EventNameArchitecturePolicyUpdated }
func (e ArchitecturePolicyUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e ArchitecturePolicyUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }

type DefaultBranchChanged struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewDefaultBranchChanged(projectID valueobjects.ProjectID, occurredAt time.Time) DefaultBranchChanged {
	return DefaultBranchChanged{projectID: projectID, occurredAt: occurredAt}
}

func (e DefaultBranchChanged) EventName() string                 { return EventNameDefaultBranchChanged }
func (e DefaultBranchChanged) OccurredAt() time.Time             { return e.occurredAt }
func (e DefaultBranchChanged) ProjectID() valueobjects.ProjectID { return e.projectID }
