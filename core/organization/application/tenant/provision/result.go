package provision

import (
	"time"

	"github.com/usegavel/gavel/core/platform/application/event"
)

type Result struct {
	TenantID                string
	AdminUserID             string
	AdminRole               string
	AdminAdmitted           bool
	AdminPersonActive       bool
	AdminOrganizationActive bool
	AdminPending            bool
	AdminActiveSince        time.Time
	Events                  []event.Event
}
