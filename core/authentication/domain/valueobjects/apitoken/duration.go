package apitoken

import (
	"fmt"
	"time"
)

const MaxDurationDays = 365

type Duration struct {
	days int
}

func NoDuration() Duration { return Duration{} }

func NewDuration(days int) (Duration, error) {
	if days < 1 || days > MaxDurationDays {
		return Duration{}, fmt.Errorf("%w: a token lasts from 1 to %d days, got %d", ErrInvalid, MaxDurationDays, days)
	}
	return Duration{days: days}, nil
}

func (d Duration) IsNone() bool { return d.days == 0 }
func (d Duration) Days() int    { return d.days }

func (d Duration) EndsAt(start time.Time) time.Time {
	if d.IsNone() {
		return time.Time{}
	}
	return start.Add(time.Duration(d.days) * 24 * time.Hour)
}
