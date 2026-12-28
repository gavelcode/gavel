package createuser

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	UserID      string
	TenantID    string
	Email       string
	DisplayName string
	Role        string
	Events      []event.Event
}
