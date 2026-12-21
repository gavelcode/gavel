package finalize

import (
	"github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/shared/application/event"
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
