package finalize

import (
	"github.com/usegavel/gavel/core/application/shared/event"
	"github.com/usegavel/gavel/core/casefile/application/judge"
)

type Result struct {
	CaseFileID string
	Verdict    judge.VerdictView
	Counters   Counters
	Delta      Delta
	Events     []event.Event
	// BaselineCreated is true only when this run wrote the first baseline for the branch.
	BaselineCreated bool
}
