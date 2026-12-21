package updatequalitygate

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	Changed bool
	Events  []event.Event
}
