package finalize

import (
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Result struct {
	CaseFileID      string
	Verdict         VerdictView
	Counters        Counters
	Delta           Delta
	Events          []event.Event
	BaselineCreated bool
}
