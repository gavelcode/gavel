package setpassword

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	UserID   string
	TenantID string
	Events   []event.Event
}
