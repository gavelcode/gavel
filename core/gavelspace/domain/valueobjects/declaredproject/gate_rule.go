package declaredproject

import "slices"

type GateKind string

const (
	KindFindings               GateKind = "findings"
	KindCoverage               GateKind = "coverage"
	KindNewCodeCoverage        GateKind = "new_code_coverage"
	KindArchitectureViolations GateKind = "architecture_violations"
	KindLicense                GateKind = "license"
)

type GateRule struct {
	kind        GateKind
	maxError    *int
	maxWarning  *int
	maxNote     *int
	max         *int
	min         *float64
	minDelta    *float64
	minResolved *int
	forbidden   []string
}

func FindingsRule(maxError, maxWarning, maxNote, minResolved *int) GateRule {
	return GateRule{kind: KindFindings, maxError: maxError, maxWarning: maxWarning, maxNote: maxNote, minResolved: minResolved}
}

func CoverageRule(min *float64, minDelta *float64) GateRule {
	return GateRule{kind: KindCoverage, min: min, minDelta: minDelta}
}

func NewCodeCoverageRule(min *float64) GateRule {
	return GateRule{kind: KindNewCodeCoverage, min: min}
}

func ViolationsRule(max *int, minResolved *int) GateRule {
	return GateRule{kind: KindArchitectureViolations, max: max, minResolved: minResolved}
}

func LicenseRule(forbidden []string) GateRule {
	return GateRule{kind: KindLicense, forbidden: slices.Clone(forbidden)}
}

func (r GateRule) Kind() GateKind      { return r.kind }
func (r GateRule) MaxError() *int      { return r.maxError }
func (r GateRule) MaxWarning() *int    { return r.maxWarning }
func (r GateRule) MaxNote() *int       { return r.maxNote }
func (r GateRule) Max() *int           { return r.max }
func (r GateRule) Min() *float64       { return r.min }
func (r GateRule) MinDelta() *float64  { return r.minDelta }
func (r GateRule) MinResolved() *int   { return r.minResolved }
func (r GateRule) Forbidden() []string { return slices.Clone(r.forbidden) }

type SeverityLimits struct {
	maxError   int
	maxWarning int
	maxNote    int
}

func (l SeverityLimits) MaxError() int   { return l.maxError }
func (l SeverityLimits) MaxWarning() int { return l.maxWarning }
func (l SeverityLimits) MaxNote() int    { return l.maxNote }

func (r GateRule) SeverityLimits() (SeverityLimits, bool) {
	if r.maxError == nil && r.maxWarning == nil && r.maxNote == nil {
		return SeverityLimits{}, false
	}
	return SeverityLimits{maxError: valueOrZero(r.maxError), maxWarning: valueOrZero(r.maxWarning), maxNote: valueOrZero(r.maxNote)}, true
}

func valueOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
