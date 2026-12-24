package casefile

import "time"

const AbandonedAfter = 24 * time.Hour

func (cf CaseFile) AbandonmentCutoff(now time.Time) time.Time {
	return now.Add(-AbandonedAfter)
}
