package adduser

import (
	"time"

	"github.com/usegavel/gavel/core/platform/application/event"
)

type Result struct {
	UserID             string
	TenantID           string
	Email              string
	DisplayName        string
	Role               string
	Admitted           bool
	PersonActive       bool
	OrganizationActive bool
	OrganizationName   string
	Pending            bool
	ActiveSince        time.Time
	Events             []event.Event
}
