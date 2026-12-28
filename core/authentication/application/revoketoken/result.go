package revoketoken

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	TokenID string
	Events  []event.Event
}
