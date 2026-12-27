package aggregates

import (
	"time"

	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

const (
	EventNameFiled   = "pleading.filed"
	EventNameAmended = "pleading.amended"
)

type Filed struct {
	pleadingID valueobjects.PleadingID
	occurredAt time.Time
}

func NewFiled(pleadingID valueobjects.PleadingID, occurredAt time.Time) Filed {
	return Filed{pleadingID: pleadingID, occurredAt: occurredAt}
}

func (e Filed) EventName() string                   { return EventNameFiled }
func (e Filed) OccurredAt() time.Time               { return e.occurredAt }
func (e Filed) PleadingID() valueobjects.PleadingID { return e.pleadingID }

type Amended struct {
	pleadingID valueobjects.PleadingID
	occurredAt time.Time
}

func NewAmended(pleadingID valueobjects.PleadingID, occurredAt time.Time) Amended {
	return Amended{pleadingID: pleadingID, occurredAt: occurredAt}
}

func (e Amended) EventName() string                   { return EventNameAmended }
func (e Amended) OccurredAt() time.Time               { return e.occurredAt }
func (e Amended) PleadingID() valueobjects.PleadingID { return e.pleadingID }
