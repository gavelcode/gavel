package file

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	PleadingID string
	Status     string
	Events     []event.Event
}
