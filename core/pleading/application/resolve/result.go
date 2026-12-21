package resolve

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	Changed bool
	Status  string
	Events  []event.Event
}
