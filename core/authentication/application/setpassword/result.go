package setpassword

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	UserID   string
	TenantID string
	Events   []event.Event
}
