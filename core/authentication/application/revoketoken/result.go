package revoketoken

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	TokenID string
	Events  []event.Event
}
