package provisiontenant

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	TenantID    string
	AdminUserID string
	Events      []event.Event
}
