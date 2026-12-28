package create

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	Name   string
	Events []event.Event
}
