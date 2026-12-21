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
	EventNameExcludePatternsUpdated    = "project.exclude_patterns_updated"
	EventNameToolSelectionUpdated      = "project.tool_selection_updated"
	EventNameBridgesUpdated            = "project.bridges_updated"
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

type ToolSelectionUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewToolSelectionUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) ToolSelectionUpdated {
	return ToolSelectionUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e ToolSelectionUpdated) EventName() string                 { return EventNameToolSelectionUpdated }
func (e ToolSelectionUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e ToolSelectionUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }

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

type ExcludePatternsUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewExcludePatternsUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) ExcludePatternsUpdated {
	return ExcludePatternsUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e ExcludePatternsUpdated) EventName() string                 { return EventNameExcludePatternsUpdated }
func (e ExcludePatternsUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e ExcludePatternsUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }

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

type BridgesUpdated struct {
	projectID  valueobjects.ProjectID
	occurredAt time.Time
}

func NewBridgesUpdated(projectID valueobjects.ProjectID, occurredAt time.Time) BridgesUpdated {
	return BridgesUpdated{projectID: projectID, occurredAt: occurredAt}
}

func (e BridgesUpdated) EventName() string                 { return EventNameBridgesUpdated }
func (e BridgesUpdated) OccurredAt() time.Time             { return e.occurredAt }
func (e BridgesUpdated) ProjectID() valueobjects.ProjectID { return e.projectID }
