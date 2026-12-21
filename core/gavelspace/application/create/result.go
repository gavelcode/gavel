package create

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	Name   string
	Events []event.Event
}
