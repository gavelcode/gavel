package logout

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	SessionID string
	Events    []event.Event
}
