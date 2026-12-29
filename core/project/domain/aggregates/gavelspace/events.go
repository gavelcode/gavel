package gavelspace

import (
	"time"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

const (
	EventNameCreated        = "gavelspace.created"
	EventNameProjectAdded   = "gavelspace.project_added"
	EventNameProjectRemoved = "gavelspace.project_removed"
)

type Created struct {
	gavelspaceName gavelspacevo.GavelspaceID
	occurredAt     time.Time
}

func NewCreated(gavelspaceName gavelspacevo.GavelspaceID, occurredAt time.Time) Created {
	return Created{gavelspaceName: gavelspaceName, occurredAt: occurredAt}
}

func (e Created) EventName() string                       { return EventNameCreated }
func (e Created) OccurredAt() time.Time                   { return e.occurredAt }
func (e Created) GavelspaceID() gavelspacevo.GavelspaceID { return e.gavelspaceName }

type ProjectAdded struct {
	gavelspaceName gavelspacevo.GavelspaceID
	projectID      projectvo.ProjectID
	occurredAt     time.Time
}

func NewProjectAdded(gavelspaceName gavelspacevo.GavelspaceID, projectID projectvo.ProjectID, occurredAt time.Time) ProjectAdded {
	return ProjectAdded{
		gavelspaceName: gavelspaceName,
		projectID:      projectID,
		occurredAt:     occurredAt,
	}
}

func (e ProjectAdded) EventName() string                       { return EventNameProjectAdded }
func (e ProjectAdded) OccurredAt() time.Time                   { return e.occurredAt }
func (e ProjectAdded) GavelspaceID() gavelspacevo.GavelspaceID { return e.gavelspaceName }
func (e ProjectAdded) ProjectID() projectvo.ProjectID          { return e.projectID }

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
