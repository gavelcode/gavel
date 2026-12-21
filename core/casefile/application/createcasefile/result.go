package createcasefile

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	CaseFileID string
	Events     []event.Event
}
