package standing

import (
	"sort"
	"strings"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Standing struct {
	findings   Findings
	violations Violations
	coverage   Coverage
	incomplete bool
	scope      projectvo.Scope
	unlooked   map[Origin]struct{}
}

func New(findings Findings, violations Violations, coverage Coverage) Standing {
	return Standing{
		findings:   findings,
		violations: violations,
		coverage:   coverage,
	}
}

func (standing Standing) Findings() Findings { return standing.findings }

func (standing Standing) Fingerprints() []string { return standing.findings.Fingerprints() }

func (standing Standing) ViolationIDs() []string { return standing.violations.IDs() }

func (standing Standing) Violations() Violations { return standing.violations }

func (standing Standing) Coverage() Coverage { return standing.coverage }

func (standing Standing) IsEmpty() bool {
	return !standing.findings.IsKnown() && !standing.violations.IsKnown() && !standing.coverage.IsMeasured()
}

func (standing Standing) IsComplete() bool { return !standing.incomplete }

func (standing Standing) OfAnIncompleteAnalysis() Standing {
	standing.incomplete = true
	return standing
}

func (standing Standing) WithCoverage(coverage Coverage) Standing {
	return Standing{findings: standing.findings, violations: standing.violations, coverage: coverage, incomplete: standing.incomplete, scope: standing.scope, unlooked: standing.unlooked}
}

func (standing Standing) LookingAt(scope projectvo.Scope) Standing {
	standing.scope = scope
	return standing
}

func (standing Standing) Scope() (projectvo.Scope, bool) {
	return standing.scope, !standing.scope.Pattern().IsZero()
}

func (standing Standing) answersForFinding(fingerprint string, filed filing) bool {
	if _, seen := standing.findings.filed[fingerprint]; seen {
		return true
	}
	if standing.leftOut(filed.origin) {
		return false
	}
	if !standing.findings.submits(filed.subtype, filed.origin.source) {
		return false
	}
	return standing.looksAtFile(filed.origin.place)
}

func (standing Standing) answersForViolation(id string, origin Origin, heldOver projectvo.Scope) bool {
	if standing.violations.holds(id) {
		return true
	}
	if standing.leftOut(origin) {
		return false
	}
	if origin.place == "" && !standing.looksAtAsMuchAs(heldOver) {
		return false
	}
	if !standing.violations.known || !standing.violations.submitted.answersFor(origin.source) {
		return false
	}
	return standing.looksAtPackage(origin.place)
}

func (standing Standing) looksAtAsMuchAs(other projectvo.Scope) bool {
	scope, scoped := standing.Scope()
	return !scoped || other.Pattern().IsZero() || scope.Equal(other)
}

func (standing Standing) looksAtFile(file string) bool {
	scope, scoped := standing.Scope()
	return !scoped || file == "" || scope.HasFile(file)
}

func (standing Standing) looksAtPackage(directory string) bool {
	scope, scoped := standing.Scope()
	return !scoped || directory == "" || scope.HasPackage(directory)
}

func (standing Standing) SpokenAboutBy(current Standing) Standing {
	return Standing{
		findings:   standing.findings.spokenAboutBy(current),
		violations: standing.violations.spokenAboutBy(current, standing.coverage.scope),
		coverage:   standing.coverage,
		incomplete: standing.incomplete,
	}
}

func (standing Standing) KeepingCoverageOf(previous Standing) Standing {
	if standing.coverage.IsMeasured() {
		return standing
	}
	return Standing{
		findings:   standing.findings,
		violations: standing.violations,
		coverage:   previous.coverage,
		incomplete: standing.incomplete,
	}
}

func (standing Standing) KeepingUnknownOf(previous Standing) Standing {
	seen := Standing{
		findings:   standing.findings.keepingUnknownOf(previous.findings, standing),
		violations: standing.violations.keepingUnknownOf(previous.violations, standing, previous.coverage.scope),
		coverage:   standing.coverage,
	}
	if standing.incomplete {
		seen = Standing{
			findings:   standing.findings.joinedTo(previous.findings),
			violations: standing.violations.joinedTo(previous.violations),
			coverage:   standing.coverage,
		}
	}
	return seen.KeepingCoverageOf(previous).completed()
}

func (standing Standing) AcceptingOnly(previous Standing, findings, violations bool) Standing {
	accepted := standing.KeepingUnknownOf(previous)
	if findings && violations {
		return accepted
	}
	ratcheted := previous.RatchetedBy(standing)
	if !findings {
		accepted.findings = ratcheted.findings
	}
	if !violations {
		accepted.violations = ratcheted.violations
	}
	return accepted
}

func (standing Standing) completed() Standing {
	standing.incomplete = false
	standing.scope = projectvo.Scope{}
	standing.unlooked = nil
	return standing
}

func (standing Standing) RetainingOnly(current Standing) Standing {
	if current.incomplete {
		return standing
	}
	return Standing{
		findings:   standing.findings.retainingOnly(current),
		violations: standing.violations.retainingOnly(current, standing.coverage.scope),
		coverage:   standing.coverage,
		incomplete: standing.incomplete,
	}
}

func (standing Standing) RatchetedBy(current Standing) Standing {
	if current.incomplete {
		return standing
	}
	return standing.RenamedAfter(current).RetainingOnly(current)
}

func (standing Standing) RenamedAfter(current Standing) Standing {
	return Standing{
		findings:   standing.findings,
		violations: standing.violations.renamedAfter(current.violations),
		coverage:   standing.coverage,
		incomplete: standing.incomplete,
	}
}

func sortedUnique(source []string) []string {
	kept := make([]string, 0, len(source))
	for _, identifier := range source {
		if strings.TrimSpace(identifier) != "" {
			kept = append(kept, identifier)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	sort.Strings(kept)
	written := 0
	for read := range kept {
		if read == 0 || kept[read] != kept[read-1] {
			kept[written] = kept[read]
			written++
		}
	}
	return kept[:written]
}

func copyStrings(source []string) []string {
	if source == nil {
		return nil
	}
	copied := make([]string, len(source))
	copy(copied, source)
	return copied
}
