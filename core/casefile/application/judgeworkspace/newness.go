package judgeworkspace

import (
	"slices"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

type Comparison int

const (
	NoBaseline Comparison = iota
	Compared
	AbsoluteRun
	NotCollected
)

func (c Comparison) String() string {
	switch c {
	case Compared:
		return "compared"
	case AbsoluteRun:
		return "absolute run"
	case NotCollected:
		return "not collected"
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
	case NotCollected:
		return "not_collected"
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
	if newness.Violations == NoBaseline && !architectureCollectedIn(collected) {
		newness.Violations = NotCollected
	}
	newness.TotalViolations = newness.NewViolations + newness.AcceptedViolations
	return newness
}

func architectureCollectedIn(collected collectevidence.Result) bool {
	return len(collected.Violations) > 0 || slices.ContainsFunc(collected.Evidences, func(evidence evidencedto.Evidence) bool { return evidence.Architecture != nil })
}
