package standing

import (
	"sort"
	"strings"
)

type Standing struct {
	findings   Findings
	violations Violations
	coverage   Coverage
	incomplete bool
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

func (standing Standing) Recorded() Standing {
	standing.incomplete = false
	return standing
}

func (standing Standing) WithCoverage(coverage Coverage) Standing {
	return Standing{findings: standing.findings, violations: standing.violations, coverage: coverage, incomplete: standing.incomplete}
}

func (standing Standing) SpokenAboutBy(current Standing) Standing {
	return Standing{
		findings:   standing.findings.spokenAboutBy(current.findings),
		violations: standing.violations,
		coverage:   standing.coverage,
		incomplete: standing.incomplete,
	}
}

func (standing Standing) KeepingFindingsOf(previous Standing) Standing {
	if standing.findings.IsKnown() {
		return standing
	}
	return Standing{findings: previous.findings, violations: standing.violations, coverage: standing.coverage, incomplete: standing.incomplete}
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

func (standing Standing) KeepingViolationsOf(previous Standing) Standing {
	if standing.violations.IsKnown() {
		return standing
	}
	return Standing{
		findings:   standing.findings,
		violations: previous.violations,
		coverage:   standing.coverage,
		incomplete: standing.incomplete,
	}
}

func (standing Standing) KeepingUnknownOf(previous Standing) Standing {
	seen := Standing{
		findings:   standing.findings.keepingUnknownOf(previous.findings),
		violations: standing.violations,
		coverage:   standing.coverage,
	}
	if standing.incomplete {
		seen = Standing{
			findings:   standing.findings.joinedTo(previous.findings),
			violations: standing.violations.joinedTo(previous.violations),
			coverage:   standing.coverage,
		}
	}
	kept := seen.KeepingViolationsOf(previous).KeepingCoverageOf(previous)
	kept.incomplete = false
	return kept
}

func (standing Standing) RetainingOnly(current Standing) Standing {
	if current.incomplete {
		return standing
	}
	return Standing{
		findings:   standing.findings.retainingOnly(current.findings),
		violations: standing.violations.retainingOnly(current.violations),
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

func intersection(own, other []string) []string {
	otherSet := make(map[string]struct{}, len(other))
	for _, identifier := range other {
		otherSet[identifier] = struct{}{}
	}
	var kept []string
	for _, identifier := range own {
		if _, present := otherSet[identifier]; present {
			kept = append(kept, identifier)
		}
	}
	return kept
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
