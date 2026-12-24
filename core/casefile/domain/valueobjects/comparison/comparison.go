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
	findings     tracking.Result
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

func OfAnIncompleteAnalysis() Option {
	return func(comparison *Comparison) { comparison.doubted = true }
}

func Between(reference, current standing.Standing, findings []finding.Finding, doubts ...Option) Comparison {
	reference = reference.RenamedAfter(current)
	var classified tracking.Result
	var fingerprints tracking.IdentifierResult
	if current.Findings().IsKnown() {
		classified = tracking.ClassifyFindings(findings, validFingerprints(reference.Fingerprints()))
		fingerprints = tracking.ClassifyIdentifiers(current.Fingerprints(), reference.Fingerprints())
	}
	compared := Comparison{
		reference:    reference,
		current:      current,
		findings:     classified,
		fingerprints: fingerprints,
		violations:   tracking.ClassifyIdentifiers(current.Violations().IDs(), reference.Violations().IDs()),
	}
	for _, doubt := range doubts {
		doubt(&compared)
	}
	if compared.doubted {
		compared.findings = compared.findings.WithoutResolved()
		compared.fingerprints = compared.fingerprints.WithoutResolved()
		compared.violations = compared.violations.WithoutResolved()
	}
	return compared
}

func validFingerprints(values []string) []finding.FingerprintID {
	valid := make([]finding.FingerprintID, 0, len(values))
	for _, value := range values {
		fingerprint, err := finding.NewFingerprintID(value)
		if err != nil {
			continue
		}
		valid = append(valid, fingerprint)
	}
	return valid
}

func (comparison Comparison) HasPrevious() bool { return !comparison.reference.IsEmpty() }

func (comparison Comparison) HasPreviousViolations() bool {
	return comparison.reference.Violations().IsKnown()
}

func (comparison Comparison) JudgesResolution() bool { return !comparison.partial }

func (comparison Comparison) Findings() tracking.Result { return comparison.findings }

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
