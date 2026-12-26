package changepassword

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	UserID string
	Events []event.Event
}
