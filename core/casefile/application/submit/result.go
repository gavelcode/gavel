package submit

import (
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Result struct {
	CaseFileID string
	Verdict    judge.VerdictView
	Counters   finalize.Counters
	Delta      finalize.Delta
	Events     []event.Event
	// BaselineCreated is true only when this run wrote the first baseline for the branch.
	BaselineCreated bool
}
