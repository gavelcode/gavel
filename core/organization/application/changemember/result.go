package changemember

import (
	"time"

	"github.com/usegavel/gavel/core/platform/application/event"
)

type Result struct {
	UserID      string
	Email       string
	DisplayName string
	Role        string
	IsActive    bool
	Pending     bool
	CreatedAt   time.Time
	Events      []event.Event
}
