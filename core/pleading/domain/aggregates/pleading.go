package aggregates

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/event"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Pleading struct {
	id        pleadingvo.PleadingID
	tenantID  tenant.TenantID
	projectID projectvo.ProjectID
	number    pleadingvo.Number
	proposal  pleadingvo.Proposal
	run       pleadingvo.JudgedRun
	filedAt   time.Time
	amendedAt time.Time
	version   int
	events    []event.DomainEvent
}

func FilePleading(
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	number pleadingvo.Number,
	proposal pleadingvo.Proposal,
	run pleadingvo.JudgedRun,
	filedAt time.Time,
) (Pleading, error) {
	if tenantID.IsZero() {
		return Pleading{}, fmt.Errorf("%w: tenantID must not be zero", pleadingvo.ErrInvalidPleading)
	}
	if err := requireContent(projectID, number, proposal, run, filedAt); err != nil {
		return Pleading{}, err
	}
	pleadingID := pleadingvo.NewPleadingID(uuid.New())
	return Pleading{
		id:        pleadingID,
		tenantID:  tenantID,
		projectID: projectID,
		number:    number,
		proposal:  proposal,
		run:       run,
		filedAt:   filedAt.UTC(),
		amendedAt: filedAt.UTC(),
		events:    []event.DomainEvent{NewFiled(pleadingID, filedAt)},
	}, nil
}

func ReconstitutePleading(
	pleadingID pleadingvo.PleadingID,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	number pleadingvo.Number,
	proposal pleadingvo.Proposal,
	run pleadingvo.JudgedRun,
	filedAt, amendedAt time.Time,
	version int,
) (Pleading, error) {
	if pleadingID.Equal(pleadingvo.PleadingID{}) {
		return Pleading{}, fmt.Errorf("%w: a stored pleading must have an id", pleadingvo.ErrInvalidPleading)
	}
	if tenantID.IsZero() {
		return Pleading{}, fmt.Errorf("%w: a stored pleading must belong to a tenant", pleadingvo.ErrInvalidPleading)
	}
	if version < 1 {
		return Pleading{}, fmt.Errorf("%w: a stored pleading has a version of at least 1, got %d", pleadingvo.ErrInvalidPleading, version)
	}
	if err := requireContent(projectID, number, proposal, run, filedAt); err != nil {
		return Pleading{}, err
	}
	if amendedAt.Before(filedAt) {
		return Pleading{}, fmt.Errorf("%w: a pleading cannot be amended before it was filed", pleadingvo.ErrInvalidPleading)
	}
	return Pleading{
		id:        pleadingID,
		tenantID:  tenantID,
		projectID: projectID,
		number:    number,
		proposal:  proposal,
		run:       run,
		filedAt:   filedAt.UTC(),
		amendedAt: amendedAt.UTC(),
		version:   version,
	}, nil
}

func requireContent(projectID projectvo.ProjectID, number pleadingvo.Number, proposal pleadingvo.Proposal, run pleadingvo.JudgedRun, occurredAt time.Time) error {
	if projectID.IsZero() {
		return fmt.Errorf("%w: projectID must not be zero", pleadingvo.ErrInvalidPleading)
	}
	if number.IsZero() {
		return fmt.Errorf("%w: a pleading needs a number", pleadingvo.ErrInvalidPleading)
	}
	if proposal.Title().IsZero() {
		return fmt.Errorf("%w: a pleading needs a proposal", pleadingvo.ErrInvalidPleading)
	}
	if run.Commit().IsZero() {
		return fmt.Errorf("%w: a pleading needs the run that judged it", pleadingvo.ErrInvalidPleading)
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: a pleading needs the time it was filed", pleadingvo.ErrInvalidPleading)
	}
	return nil
}

func (p *Pleading) Amend(proposal pleadingvo.Proposal, run pleadingvo.JudgedRun, amendedAt time.Time) (bool, error) {
	if proposal.Title().IsZero() {
		return false, fmt.Errorf("%w: an amendment needs a proposal", pleadingvo.ErrInvalidPleading)
	}
	if run.Commit().IsZero() {
		return false, fmt.Errorf("%w: an amendment needs the run that judged it", pleadingvo.ErrInvalidPleading)
	}
	if amendedAt.IsZero() {
		return false, fmt.Errorf("%w: an amendment needs the time it was made", pleadingvo.ErrInvalidPleading)
	}
	proposal = proposal.KeepingWhatWasKnown(p.proposal)
	if run.OlderThan(p.run) {
		return false, nil
	}
	if proposal.Equal(p.proposal) && run.Equal(p.run) {
		return false, nil
	}
	p.proposal = proposal
	p.run = run
	if amendedAt.After(p.amendedAt) {
		p.amendedAt = amendedAt.UTC()
	}
	p.events = append(p.events, NewAmended(p.id, p.amendedAt))
	return true, nil
}

func (p Pleading) ID() pleadingvo.PleadingID      { return p.id }
func (p Pleading) TenantID() tenant.TenantID      { return p.tenantID }
func (p Pleading) ProjectID() projectvo.ProjectID { return p.projectID }
func (p Pleading) Number() pleadingvo.Number      { return p.number }
func (p Pleading) Proposal() pleadingvo.Proposal  { return p.proposal }
func (p Pleading) Run() pleadingvo.JudgedRun      { return p.run }
func (p Pleading) FiledAt() time.Time             { return p.filedAt }
func (p Pleading) AmendedAt() time.Time           { return p.amendedAt }
func (p Pleading) Version() int                   { return p.version }

func (p Pleading) Events() []event.DomainEvent {
	return slices.Clone(p.events)
}

func (p *Pleading) ClearEvents() {
	p.events = nil
}
