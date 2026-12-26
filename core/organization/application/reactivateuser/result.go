package reactivateuser

import (
	"time"

	"github.com/usegavel/gavel/core/shared/application/event"
)

type Result struct {
	UserID      string
	Email       string
	DisplayName string
	Role        string
	IsActive    bool
	CreatedAt   time.Time
	Events      []event.Event
}
