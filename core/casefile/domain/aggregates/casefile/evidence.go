package casefile

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Evidence struct {
	id          EvidenceID
	subtype     evidence.Subtype
	source      evidence.Source
	content     evidence.Content
	collectedAt time.Time
}

func NewEvidence(subtype evidence.Subtype, source evidence.Source, content evidence.Content, collectedAt time.Time) (Evidence, error) {
	evidenceID := NewEvidenceID(uuid.New())
	return buildEvidence(evidenceID, subtype, source, content, collectedAt)
}

func ReconstituteEvidence(evidenceID EvidenceID, subtype evidence.Subtype, source evidence.Source, content evidence.Content, collectedAt time.Time) (Evidence, error) {
	if evidenceID.IsZero() {
		return Evidence{}, fmt.Errorf("%w: id must not be zero", evidence.ErrInvalidEvidence)
	}
	return buildEvidence(evidenceID, subtype, source, content, collectedAt)
}

func buildEvidence(evidenceID EvidenceID, subtype evidence.Subtype, source evidence.Source, content evidence.Content, collectedAt time.Time) (Evidence, error) {
	if content == nil {
		return Evidence{}, fmt.Errorf("%w: content must not be nil", evidence.ErrInvalidEvidence)
	}
	if collectedAt.IsZero() {
		return Evidence{}, fmt.Errorf("%w: collected_at must not be zero", evidence.ErrInvalidEvidence)
	}
	if content.Subtype() != subtype {
		return Evidence{}, fmt.Errorf("%w: content subtype %q does not match expected subtype %q", evidence.ErrInvalidEvidence, content.Subtype(), subtype)
	}

	return Evidence{
		id:          evidenceID,
		subtype:     subtype,
		source:      source,
		content:     content,
		collectedAt: collectedAt,
	}, nil
}

func (e Evidence) ID() EvidenceID            { return e.id }
func (e Evidence) Subtype() evidence.Subtype { return e.subtype }
func (e Evidence) Source() evidence.Source   { return e.source }
func (e Evidence) Content() evidence.Content { return e.content }
func (e Evidence) CollectedAt() time.Time    { return e.collectedAt }
func (e Evidence) Type() evidence.Type       { return e.subtype.Type() }

func (e Evidence) SaysTheSameAs(other Evidence) bool {
	return e.subtype == other.subtype && e.source == other.source && e.content.Equal(other.content)
}
