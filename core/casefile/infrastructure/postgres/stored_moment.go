package postgres

import "time"

const storedMomentLayout = "2006-01-02T15:04:05.000000Z"

func storedMoment(moment time.Time) string {
	return moment.UTC().Format(storedMomentLayout)
}
