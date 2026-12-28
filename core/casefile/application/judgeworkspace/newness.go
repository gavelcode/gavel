package judgeworkspace

import (
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

type Newness struct {
	FindingsCompared   bool
	NewFindings        int
	AcceptedFindings   int
	ViolationsCompared bool
	NewViolations      int
	AcceptedViolations int
}

func newnessOf(collected collectevidence.Result, delta finalize.Delta, absolute bool) Newness {
	newness := Newness{
		NewFindings:   collected.FindingsCount,
		NewViolations: distinctViolations(collected.Violations),
	}
	if delta.HasPrevious && !absolute {
		newness.FindingsCompared = true
		newness.NewFindings = delta.NewCount
		newness.AcceptedFindings = delta.ExistingCount
	}
	if delta.HasArchPrevious && !absolute {
		newness.ViolationsCompared = true
		newness.NewViolations = delta.NewViolationsCount
		newness.AcceptedViolations = delta.ExistingViolationsCount
	}
	return newness
}
