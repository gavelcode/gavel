package submit

import (
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type Result struct {
	CaseFileID      string
	Verdict         finalize.VerdictView
	Counters        finalize.Counters
	Delta           finalize.Delta
	Events          []event.Event
	BaselineCreated bool
	BaselineFailure error
}
