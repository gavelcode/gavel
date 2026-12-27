package file

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	PleadingID string
	Created    bool
	Events     []event.Event
}
