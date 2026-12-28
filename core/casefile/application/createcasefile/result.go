package createcasefile

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	CaseFileID string
	Events     []event.Event
}
