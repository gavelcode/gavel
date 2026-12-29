package valueobjects

import (
	"fmt"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Proposal struct {
	title      Title
	petitioner Petitioner
	source     projectvo.Branch
	target     projectvo.Branch
}

func NewProposal(title Title, petitioner Petitioner, source, target projectvo.Branch) (Proposal, error) {
	if title.IsZero() {
		return Proposal{}, fmt.Errorf("%w: a proposal needs a title", ErrInvalidPleading)
	}
	if source.IsZero() {
		return Proposal{}, fmt.Errorf("%w: a proposal needs a source branch", ErrInvalidPleading)
	}
	if target.IsZero() {
		return Proposal{}, fmt.Errorf("%w: a proposal needs a target branch", ErrInvalidPleading)
	}
	return Proposal{title: title, petitioner: petitioner, source: source, target: target}, nil
}

func (proposal Proposal) Title() Title             { return proposal.title }
func (proposal Proposal) Petitioner() Petitioner   { return proposal.petitioner }
func (proposal Proposal) Source() projectvo.Branch { return proposal.source }
func (proposal Proposal) Target() projectvo.Branch { return proposal.target }

func (proposal Proposal) KeepingWhatWasKnown(previous Proposal) Proposal {
	if proposal.petitioner.IsZero() {
		proposal.petitioner = previous.petitioner
	}
	return proposal
}

func (proposal Proposal) Equal(other Proposal) bool {
	return proposal.title.Equal(other.title) &&
		proposal.petitioner.Equal(other.petitioner) &&
		proposal.source.Equal(other.source) &&
		proposal.target.Equal(other.target)
}
