package login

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
	Permissions        []string
	MustChangePassword bool
	SessionToken       string
	SessionExpiresAt   time.Time
	Events             []event.Event
}
