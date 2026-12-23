package aggregates

import (
	"time"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	EventNameRegistered           = "project.registered"
	EventNameQualityGateUpdated   = "project.quality_gate_updated"
	EventNameLanguagesUpdated     = "project.languages_updated"
	EventNameDefaultBranchChanged = "project.default_branch_changed"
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

type Registered struct {
	projectID  valueobjects.ProjectID
	tenantID   tenant.TenantID
	key        valueobjects.Key
	occurredAt time.Time
}

func NewRegistered(projectID valueobjects.ProjectID, tenantID tenant.TenantID, key valueobjects.Key, occurredAt time.Time) Registered {
	return Registered{projectID: projectID, tenantID: tenantID, key: key, occurredAt: occurredAt}
}

func (e Registered) EventName() string                 { return EventNameRegistered }
func (e Registered) OccurredAt() time.Time             { return e.occurredAt }
func (e Registered) ProjectID() valueobjects.ProjectID { return e.projectID }
func (e Registered) TenantID() tenant.TenantID         { return e.tenantID }
func (e Registered) Key() string                       { return e.key.String() }
