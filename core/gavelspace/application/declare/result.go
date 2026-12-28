package declare

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	Created bool
	Added   []string
	Events  []event.Event
}
