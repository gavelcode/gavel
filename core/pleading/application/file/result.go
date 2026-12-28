package file

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	PleadingID string
	Created    bool
	Events     []event.Event
}
