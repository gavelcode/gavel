package changeemail

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	UserID   string
	TenantID string
	Email    string
	Events   []event.Event
}
