package comparison

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/platform/domain/percent"
)

type Comparison struct {
	reference    standing.Standing
	current      standing.Standing
	fingerprints tracking.IdentifierResult
	violations   tracking.IdentifierResult
	resolved     map[evidence.Subtype]int
	partial      bool
	doubted      bool
}

type Option func(*Comparison)

func OverPartOfTheProject() Option {
	return func(comparison *Comparison) {
		comparison.partial = true
		comparison.doubted = true
	}
}

func Between(reference, current standing.Standing, doubts ...Option) Comparison {
	reference = reference.RenamedAfter(current)
	answered := reference.SpokenAboutBy(current)
	var fingerprints tracking.IdentifierResult
	var resolved map[evidence.Subtype]int
	if current.Findings().IsKnown() {
		fingerprints = tracking.ClassifyIdentifiers(current.Fingerprints(), answered.Fingerprints())
		resolved = resolvedBySubtype(answered, current)
	}
	compared := Comparison{
		reference:    reference,
		current:      current,
		fingerprints: fingerprints,
		resolved:     resolved,
		violations:   tracking.ClassifyIdentifiers(current.Violations().IDs(), answered.Violations().IDs()),
	}
	for _, doubt := range doubts {
		doubt(&compared)
	}
	if !current.IsComplete() {
		compared.doubted = true
	}
	if compared.doubted {
		compared.fingerprints = compared.fingerprints.WithoutResolved()
		compared.resolved = nil
		compared.violations = compared.violations.WithoutResolved()
	}
	return compared
}

func resolvedBySubtype(answered, current standing.Standing) map[evidence.Subtype]int {
	seen := make(map[string]struct{})
	for _, fingerprint := range current.Fingerprints() {
		seen[fingerprint] = struct{}{}
	}
	resolved := make(map[evidence.Subtype]int)
	for subtype, fingerprints := range answered.Findings().BySubtype() {
		for _, fingerprint := range fingerprints {
			if _, present := seen[fingerprint]; !present {
				resolved[subtype]++
			}
		}
	}
	return resolved
}

func (comparison Comparison) HasPrevious() bool { return !comparison.reference.IsEmpty() }

func (comparison Comparison) HasPreviousFindings() bool {
	return comparison.reference.Findings().IsKnown()
}

func (comparison Comparison) HasPreviousViolations() bool {
	return comparison.reference.Violations().IsKnown()
}

func (comparison Comparison) ReferenceKnew(subtype evidence.Subtype) bool {
	if subtype == evidence.SubtypeArchitecture {
		return comparison.reference.Violations().IsKnown()
	}
	return comparison.reference.Findings().Knows(subtype)
}

func (comparison Comparison) ResolvedAreKnown() bool { return !comparison.doubted }

func (comparison Comparison) WhyResolvedAreUnknown() string {
	switch {
	case !comparison.doubted:
		return ""
	case !comparison.current.IsComplete():
		return "the analysis is incomplete"
	}
	return "the run is over part of the project"
}

func (comparison Comparison) JudgesResolution() bool { return !comparison.partial }

func (comparison Comparison) Fingerprints() tracking.IdentifierResult { return comparison.fingerprints }

func (comparison Comparison) Violations() (tracking.IdentifierResult, bool) {
	if !comparison.current.Violations().IsKnown() {
		return tracking.IdentifierResult{}, false
	}
	return comparison.violations, true
}

func (comparison Comparison) FindingIsNew(id finding.FingerprintID) bool {
	return !comparison.fingerprints.WasAlreadyThere(id.Value())
}

func (comparison Comparison) ViolationIsNew(id string) bool {
	if !comparison.current.Violations().IsKnown() {
		return false
	}
	return !comparison.violations.WasAlreadyThere(id)
}

func (comparison Comparison) Resolved(subtype evidence.Subtype) int {
	if subtype == evidence.SubtypeArchitecture {
		if !comparison.current.Violations().IsKnown() {
			return 0
		}
		return comparison.violations.ResolvedCount()
	}
	return comparison.resolved[subtype]
}

func (comparison Comparison) CoverageChange() (float64, bool) {
	previous, previousMeasured := comparison.reference.Coverage().Percent()
	current, currentMeasured := comparison.current.Coverage().Percent()
	if !previousMeasured || !currentMeasured || comparison.MeasuredOverAnotherScope() {
		return 0, false
	}
	return percent.Figure(current).Minus(percent.Figure(previous)).Float(), true
}

func (comparison Comparison) MeasuredOverAnotherScope() bool {
	previous, previousKnown := comparison.reference.Coverage().Scope()
	current, currentKnown := comparison.current.Coverage().Scope()
	return previousKnown && currentKnown && !previous.Equal(current)
}

func (comparison Comparison) WhyCoverageChangeIsUnknown() string {
	if comparison.MeasuredOverAnotherScope() {
		return "the baseline measured another scope"
	}
	return "the baseline has no coverage"
}
