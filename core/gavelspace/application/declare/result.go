package declare

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	Created bool
	Added   []string
	Events  []event.Event
}
