package standing

import (
	"sort"
	"strings"
)

type Standing struct {
	findings   Findings
	violations Violations
	coverage   Coverage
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

func (standing Standing) WithCoverage(coverage Coverage) Standing {
	return Standing{findings: standing.findings, violations: standing.violations, coverage: coverage}
}

func (standing Standing) KeepingFindingsOf(previous Standing) Standing {
	if standing.findings.IsKnown() {
		return standing
	}
	return Standing{findings: previous.findings, violations: standing.violations, coverage: standing.coverage}
}

func (standing Standing) KeepingCoverageOf(previous Standing) Standing {
	if standing.coverage.IsMeasured() {
		return standing
	}
	return Standing{
		findings:   standing.findings,
		violations: standing.violations,
		coverage:   previous.coverage,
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
	}
}

func (standing Standing) KeepingUnknownOf(previous Standing) Standing {
	return standing.KeepingFindingsOf(previous).KeepingViolationsOf(previous).KeepingCoverageOf(previous)
}

func (standing Standing) RetainingOnly(current Standing) Standing {
	return Standing{
		findings:   standing.findings.retainingOnly(current.findings),
		violations: standing.violations.retainingOnly(current.violations),
		coverage:   standing.coverage,
	}
}

func (standing Standing) RenamedAfter(current Standing) Standing {
	return Standing{
		findings:   standing.findings,
		violations: standing.violations.renamedAfter(current.violations),
		coverage:   standing.coverage,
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
