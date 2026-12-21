package aggregates

import (
	"time"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	EventNameCaseFileOpened    = "casefile.opened"
	EventNameEvidenceCollected = "casefile.evidence_collected"
	EventNameVerdictRendered   = "casefile.verdict_rendered"
	EventNameQualityGateFailed = "casefile.quality_gate_failed"
)

type CaseFileOpened struct {
	caseFileID casefilevo.CaseFileID
	projectID  projectvo.ProjectID
	commitSHA  casefilevo.CommitSHA
	branch     casefilevo.Branch
	occurredAt time.Time
}

func NewCaseFileOpened(caseFileID casefilevo.CaseFileID, projectID projectvo.ProjectID, commitSHA casefilevo.CommitSHA, branch casefilevo.Branch, occurredAt time.Time) CaseFileOpened {
	return CaseFileOpened{
		caseFileID: caseFileID,
		projectID:  projectID,
		commitSHA:  commitSHA,
		branch:     branch,
		occurredAt: occurredAt,
	}
}

func (e CaseFileOpened) EventName() string                 { return EventNameCaseFileOpened }
func (e CaseFileOpened) OccurredAt() time.Time             { return e.occurredAt }
func (e CaseFileOpened) CaseFileID() casefilevo.CaseFileID { return e.caseFileID }
func (e CaseFileOpened) ProjectID() projectvo.ProjectID    { return e.projectID }
func (e CaseFileOpened) CommitSHA() string                 { return e.commitSHA.String() }
func (e CaseFileOpened) Branch() string                    { return e.branch.String() }

type EvidenceCollected struct {
	caseFileID casefilevo.CaseFileID
	projectID  projectvo.ProjectID
	subtype    evidence.Subtype
	source     evidence.Source
	occurredAt time.Time
}

func NewEvidenceCollected(caseFileID casefilevo.CaseFileID, projectID projectvo.ProjectID, subtype evidence.Subtype, source evidence.Source, occurredAt time.Time) EvidenceCollected {
	return EvidenceCollected{
		caseFileID: caseFileID,
		projectID:  projectID,
		subtype:    subtype,
		source:     source,
		occurredAt: occurredAt,
	}
}

func (e EvidenceCollected) EventName() string                 { return EventNameEvidenceCollected }
func (e EvidenceCollected) OccurredAt() time.Time             { return e.occurredAt }
func (e EvidenceCollected) CaseFileID() casefilevo.CaseFileID { return e.caseFileID }
func (e EvidenceCollected) ProjectID() projectvo.ProjectID    { return e.projectID }
func (e EvidenceCollected) Subtype() string                   { return e.subtype.String() }
func (e EvidenceCollected) Source() string                    { return e.source.String() }

type VerdictRendered struct {
	caseFileID casefilevo.CaseFileID
	projectID  projectvo.ProjectID
	outcome    verdict.Outcome
	occurredAt time.Time
}

func NewVerdictRendered(caseFileID casefilevo.CaseFileID, projectID projectvo.ProjectID, outcome verdict.Outcome, occurredAt time.Time) VerdictRendered {
	return VerdictRendered{
		caseFileID: caseFileID,
		projectID:  projectID,
		outcome:    outcome,
		occurredAt: occurredAt,
	}
}

func (e VerdictRendered) EventName() string                 { return EventNameVerdictRendered }
func (e VerdictRendered) OccurredAt() time.Time             { return e.occurredAt }
func (e VerdictRendered) CaseFileID() casefilevo.CaseFileID { return e.caseFileID }
func (e VerdictRendered) ProjectID() projectvo.ProjectID    { return e.projectID }
func (e VerdictRendered) Outcome() string                   { return e.outcome.String() }

type QualityGateFailed struct {
	caseFileID      casefilevo.CaseFileID
	projectID       projectvo.ProjectID
	failingSubtypes []evidence.Subtype
	occurredAt      time.Time
}

func NewQualityGateFailed(caseFileID casefilevo.CaseFileID, projectID projectvo.ProjectID, failingSubtypes []evidence.Subtype, occurredAt time.Time) QualityGateFailed {
	copied := make([]evidence.Subtype, len(failingSubtypes))
	copy(copied, failingSubtypes)
	return QualityGateFailed{
		caseFileID:      caseFileID,
		projectID:       projectID,
		failingSubtypes: copied,
		occurredAt:      occurredAt,
	}
}

func (e QualityGateFailed) EventName() string                 { return EventNameQualityGateFailed }
func (e QualityGateFailed) OccurredAt() time.Time             { return e.occurredAt }
func (e QualityGateFailed) CaseFileID() casefilevo.CaseFileID { return e.caseFileID }
func (e QualityGateFailed) ProjectID() projectvo.ProjectID    { return e.projectID }

func (e QualityGateFailed) FailingSubtypes() []string {
	names := make([]string, len(e.failingSubtypes))
	for index, subtype := range e.failingSubtypes {
		names[index] = subtype.String()
	}
	return names
}
