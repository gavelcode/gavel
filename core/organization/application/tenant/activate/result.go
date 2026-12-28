package activate

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	TenantID string
	Events   []event.Event
}
