package ingestevidence

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	EvidenceIDs []string
	Events      []event.Event
}
