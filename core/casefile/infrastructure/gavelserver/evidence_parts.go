package gavelserver

import "github.com/usegavel/gavel/core/casefile/application/evidencedto"

const (
	maxEvidenceBytes = 3 << 20

	findingOverheadBytes  = 256
	evidenceOverheadBytes = 256
	escapeAllowance       = 2
)

func estimatedBytes(held evidencedto.Evidence) int {
	size := evidenceOverheadBytes
	for _, reported := range held.Findings {
		size += findingBytes(reported)
	}
	return size
}

func findingBytes(reported evidencedto.Finding) int {
	text := len(reported.Tool) + len(reported.RuleID) + len(reported.Severity) + len(reported.FilePath) +
		len(reported.Message) + len(reported.FingerprintID) + len(reported.Provenance)
	return findingOverheadBytes + escapeAllowance*text
}

func evidenceParts(held evidencedto.Evidence, maxBytes int) []evidencedto.Evidence {
	if held.Findings == nil || estimatedBytes(held) <= maxBytes {
		return []evidencedto.Evidence{held}
	}
	var parts []evidencedto.Evidence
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

func newPart(held evidencedto.Evidence, position int) evidencedto.Evidence {
	part := evidencedto.Evidence{Subtype: held.Subtype, Source: held.Source, CollectedAt: held.CollectedAt, Findings: []evidencedto.Finding{}}
	if position == 0 {
		part.ID = held.ID
	}
	return part
}
