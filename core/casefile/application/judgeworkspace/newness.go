package judgeworkspace

import (
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

type Comparison int

const (
	NoBaseline Comparison = iota
	Compared
	AbsoluteRun
)

func (c Comparison) String() string {
	switch c {
	case Compared:
		return "compared"
	case AbsoluteRun:
		return "absolute run"
	default:
		return "no baseline"
	}
}

func (c Comparison) Key() string {
	switch c {
	case Compared:
		return "compared"
	case AbsoluteRun:
		return "absolute"
	default:
		return "no_baseline"
	}
}

type Newness struct {
	Findings           Comparison
	NewFindings        int
	AcceptedFindings   int
	Violations         Comparison
	NewViolations      int
	AcceptedViolations int
	TotalViolations    int
}

func newnessOf(collected collectevidence.Result, delta finalize.Delta, absolute bool) Newness {
	if absolute {
		return Newness{Findings: AbsoluteRun, Violations: AbsoluteRun, TotalViolations: distinctViolations(collected.Violations)}
	}
	newness := Newness{
		NewFindings:   collected.FindingsCount,
		NewViolations: distinctViolations(collected.Violations),
	}
	if delta.HasPreviousFindings {
		newness.Findings = Compared
		newness.NewFindings = delta.NewCount
		newness.AcceptedFindings = delta.ExistingCount
	}
	if delta.HasArchPrevious {
		newness.Violations = Compared
		newness.NewViolations = delta.NewViolationsCount
		newness.AcceptedViolations = delta.ExistingViolationsCount
	}
	newness.TotalViolations = newness.NewViolations + newness.AcceptedViolations
	return newness
}
