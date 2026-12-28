package logout

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	SessionID string
	Events    []event.Event
}
