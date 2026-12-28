package changepassword

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	UserID string
	Events []event.Event
}
