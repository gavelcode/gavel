package aggregates

import (
	"time"

	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	EventNameProjectAdded   = "gavelspace.project_added"
	EventNameProjectRemoved = "gavelspace.project_removed"
)

type ProjectAdded struct {
	gavelspaceName gavelspacevo.GavelspaceID
	projectID      projectvo.ProjectID
	targetPattern  projectvo.TargetPattern
	occurredAt     time.Time
}

func NewProjectAdded(gavelspaceName gavelspacevo.GavelspaceID, projectID projectvo.ProjectID, targetPattern projectvo.TargetPattern, occurredAt time.Time) ProjectAdded {
	return ProjectAdded{
		gavelspaceName: gavelspaceName,
		projectID:      projectID,
		targetPattern:  targetPattern,
		occurredAt:     occurredAt,
	}
}

func (e ProjectAdded) EventName() string                       { return EventNameProjectAdded }
func (e ProjectAdded) OccurredAt() time.Time                   { return e.occurredAt }
func (e ProjectAdded) GavelspaceID() gavelspacevo.GavelspaceID { return e.gavelspaceName }
func (e ProjectAdded) ProjectID() projectvo.ProjectID          { return e.projectID }
func (e ProjectAdded) TargetPattern() string                   { return e.targetPattern.String() }

type ProjectRemoved struct {
	gavelspaceName gavelspacevo.GavelspaceID
	projectID      projectvo.ProjectID
	occurredAt     time.Time
}

func NewProjectRemoved(gavelspaceName gavelspacevo.GavelspaceID, projectID projectvo.ProjectID, occurredAt time.Time) ProjectRemoved {
	return ProjectRemoved{
		gavelspaceName: gavelspaceName,
		projectID:      projectID,
		occurredAt:     occurredAt,
	}
}

func (e ProjectRemoved) EventName() string                       { return EventNameProjectRemoved }
func (e ProjectRemoved) OccurredAt() time.Time                   { return e.occurredAt }
func (e ProjectRemoved) GavelspaceID() gavelspacevo.GavelspaceID { return e.gavelspaceName }
func (e ProjectRemoved) ProjectID() projectvo.ProjectID          { return e.projectID }
