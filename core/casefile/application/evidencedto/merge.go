package evidencedto

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

type mergeKey struct {
	subtype    string
	source     string
	provenance string
}

func MergeFindings(evidences []Evidence) []Evidence {
	var merged []Evidence
	open := make(map[mergeKey]int)
	for _, each := range evidences {
		key, mergeable := keyOf(each)
		if !mergeable {
			merged = append(merged, each)
			continue
		}
		position, started := open[key]
		if !started {
			open[key] = len(merged)
			merged = append(merged, Evidence{ID: each.ID, Subtype: each.Subtype, Source: each.Source, CollectedAt: each.CollectedAt, Findings: []Finding{}})
			position = len(merged) - 1
		}
		merged[position].Findings = append(merged[position].Findings, each.Findings...)
	}
	return distinctFindings(merged)
}

func keyOf(held Evidence) (mergeKey, bool) {
	if held.Findings == nil || held.Coverage != nil || held.NewCodeCoverage != nil || held.License != nil || held.Architecture != nil || held.ToolExecution != nil {
		return mergeKey{}, false
	}
	subtype, err := evidence.NewSubtype(held.Subtype)
	if err != nil || !subtype.IsFindingBased() {
		return mergeKey{}, false
	}
	provenance := ""
	for index, reported := range held.Findings {
		if index == 0 {
			provenance = reported.Provenance
			continue
		}
		if reported.Provenance != provenance {
			return mergeKey{}, false
		}
	}
	return mergeKey{subtype: held.Subtype, source: held.Source, provenance: provenance}, true
}

func distinctFindings(evidences []Evidence) []Evidence {
	for index, each := range evidences {
		if len(each.Findings) < 2 {
			continue
		}
		converted, err := toDomainFindings(each.Findings)
		if err != nil {
			continue
		}
		evidences[index].Findings = fromDomainFindings(finding.Distinct(converted))
	}
	return evidences
}
