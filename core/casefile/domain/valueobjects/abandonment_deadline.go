package valueobjects

import (
	"fmt"
	"time"
)

const AbandonedAfter = 24 * time.Hour

type AbandonmentDeadline struct {
	openedUntil time.Time
}

func NewAbandonmentDeadline(now time.Time) (AbandonmentDeadline, error) {
	if now.IsZero() {
		return AbandonmentDeadline{}, fmt.Errorf("%w: the moment of the deadline must not be zero", ErrInvalidCaseFile)
	}
	return AbandonmentDeadline{openedUntil: now.Add(-AbandonedAfter)}, nil
}

func (deadline AbandonmentDeadline) Passed(openedAt time.Time) bool {
	return !openedAt.After(deadline.openedUntil)
}

func (deadline AbandonmentDeadline) OpenedUntil() time.Time { return deadline.openedUntil }
