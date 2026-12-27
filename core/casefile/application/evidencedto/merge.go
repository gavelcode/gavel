package evidencedto

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

const (
	MaxEvidenceBytes = 3 << 20

	findingOverheadBytes  = 256
	evidenceOverheadBytes = 256
	escapeAllowance       = 2
)

type mergeKey struct {
	subtype    string
	source     string
	provenance string
}

func EstimatedBytes(held Evidence) int {
	size := evidenceOverheadBytes
	for _, reported := range held.Findings {
		size += findingBytes(reported)
	}
	return size
}

func findingBytes(reported Finding) int {
	text := len(reported.Tool) + len(reported.RuleID) + len(reported.Severity) + len(reported.FilePath) +
		len(reported.Message) + len(reported.FingerprintID) + len(reported.Provenance)
	return findingOverheadBytes + escapeAllowance*text
}

func MergeFindings(evidences []Evidence, maxBytes int) []Evidence {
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
	return splitLarge(distinctFindings(merged), maxBytes)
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

func splitLarge(evidences []Evidence, maxBytes int) []Evidence {
	var parts []Evidence
	for _, each := range evidences {
		if each.Findings == nil || EstimatedBytes(each) <= maxBytes {
			parts = append(parts, each)
			continue
		}
		parts = append(parts, splitEvidence(each, maxBytes)...)
	}
	return parts
}

func splitEvidence(held Evidence, maxBytes int) []Evidence {
	var parts []Evidence
	current := newPart(held, len(parts))
	size := evidenceOverheadBytes
	for _, reported := range held.Findings {
		cost := findingBytes(reported)
		if len(current.Findings) > 0 && size+cost > maxBytes {
			parts = append(parts, current)
			current = newPart(held, len(parts))
			size = evidenceOverheadBytes
		}
		current.Findings = append(current.Findings, reported)
		size += cost
	}
	return append(parts, current)
}

func newPart(held Evidence, position int) Evidence {
	part := Evidence{Subtype: held.Subtype, Source: held.Source, CollectedAt: held.CollectedAt, Findings: []Finding{}}
	if position == 0 {
		part.ID = held.ID
	}
	return part
}
