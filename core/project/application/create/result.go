package create

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	ProjectID string
	Events    []event.Event
}
