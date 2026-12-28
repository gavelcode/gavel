package ingestevidence

import "github.com/usegavel/gavel/core/platform/application/event"

type Result struct {
	EvidenceIDs []string
	Events      []event.Event
}
