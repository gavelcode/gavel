package create

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	TenantID    string
	Slug        string
	DisplayName string
	Events      []event.Event
}
