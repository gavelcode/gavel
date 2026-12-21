package create

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	ProjectID string
	Events    []event.Event
}
