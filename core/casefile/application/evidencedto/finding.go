package evidencedto

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

type Finding struct {
	Tool          string
	RuleID        string
	Severity      string
	FilePath      string
	Line          int
	Message       string
	FingerprintID string
	Provenance    string
}

func ExtractFindings(evidences []Evidence) []Finding {
	var out []Finding
	position := make(map[string]int)
	for _, ev := range evidences {
		for _, reported := range ev.Findings {
			if reported.FingerprintID != "" {
				if at, dup := position[reported.FingerprintID]; dup {
					if isWorseSeverity(reported.Severity, out[at].Severity) {
						out[at] = reported
					}
					continue
				}
				position[reported.FingerprintID] = len(out)
			}
			out = append(out, reported)
		}
	}
	return out
}

func CheckSeverity(text string) error {
	if _, err := finding.NewSeverity(text); err != nil {
		return fmt.Errorf("severity: %w", err)
	}
	return nil
}

func isWorseSeverity(candidate, kept string) bool {
	worse, err := finding.NewSeverity(candidate)
	if err != nil {
		return false
	}
	known, err := finding.NewSeverity(kept)
	if err != nil {
		return true
	}
	return worse.IsWorseThan(known)
}

func fromDomainFindings(findings []finding.Finding) []Finding {
	out := make([]Finding, 0, len(findings))
	for _, domainFinding := range findings {
		out = append(out, Finding{
			Tool:          domainFinding.Tool(),
			RuleID:        domainFinding.RuleID(),
			Severity:      domainFinding.Severity().String(),
			FilePath:      domainFinding.FilePath(),
			Line:          domainFinding.Line(),
			Message:       domainFinding.Message(),
			FingerprintID: domainFinding.ID().Value(),
			Provenance:    domainFinding.Provenance().String(),
		})
	}
	return out
}

func toDomainFindings(dtos []Finding) ([]finding.Finding, error) {
	out := make([]finding.Finding, 0, len(dtos))
	for index, input := range dtos {
		severity, err := finding.NewSeverity(input.Severity)
		if err != nil {
			return nil, fmt.Errorf("findings[%d] severity: %w", index, err)
		}
		fingerprint, err := finding.NewFingerprintID(input.FingerprintID)
		if err != nil {
			return nil, fmt.Errorf("findings[%d] fingerprint: %w", index, err)
		}
		provenance, err := evidence.NewProvenance(input.Provenance)
		if err != nil {
			return nil, fmt.Errorf("findings[%d] provenance: %w", index, err)
		}
		domainFinding, err := finding.NewFinding(input.Tool, input.RuleID, severity, input.FilePath, input.Line, input.Message, fingerprint)
		if err != nil {
			return nil, fmt.Errorf("findings[%d]: %w", index, err)
		}
		domainFinding = domainFinding.WithProvenance(provenance)
		out = append(out, domainFinding)
	}
	return out, nil
}
