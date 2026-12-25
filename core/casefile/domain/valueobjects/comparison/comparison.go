package comparison

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
)

type Comparison struct {
	reference    standing.Standing
	current      standing.Standing
	fingerprints tracking.IdentifierResult
	violations   tracking.IdentifierResult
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
	var fingerprints tracking.IdentifierResult
	if current.Findings().IsKnown() {
		fingerprints = tracking.ClassifyIdentifiers(current.Fingerprints(), reference.Fingerprints())
	}
	compared := Comparison{
		reference:    reference,
		current:      current,
		fingerprints: fingerprints,
		violations:   tracking.ClassifyIdentifiers(current.Violations().IDs(), reference.Violations().IDs()),
	}
	for _, doubt := range doubts {
		doubt(&compared)
	}
	if !current.IsComplete() {
		compared.doubted = true
	}
	if compared.doubted {
		compared.fingerprints = compared.fingerprints.WithoutResolved()
		compared.violations = compared.violations.WithoutResolved()
	}
	return compared
}

func (comparison Comparison) HasPrevious() bool { return !comparison.reference.IsEmpty() }

func (comparison Comparison) HasPreviousViolations() bool {
	return comparison.reference.Violations().IsKnown()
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
	return comparison.fingerprints.ResolvedCount()
}

func (comparison Comparison) CoverageChange() (float64, bool) {
	previous, previousMeasured := comparison.reference.Coverage().Percent()
	current, currentMeasured := comparison.current.Coverage().Percent()
	if !previousMeasured || !currentMeasured {
		return 0, false
	}
	return current - previous, true
}
