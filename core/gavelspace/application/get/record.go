package get

import "time"

type Record struct {
	Name       string
	ProjectIDs []string
	CreatedAt  time.Time
}
