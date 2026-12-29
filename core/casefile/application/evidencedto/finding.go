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
	for _, ev := range evidences {
		out = append(out, ev.Findings...)
	}
	return distinct(out)
}

func distinct(findings []Finding) []Finding {
	if len(findings) < 2 {
		return findings
	}
	converted, err := toDomainFindings(findings)
	if err != nil {
		return findings
	}
	return fromDomainFindings(finding.Distinct(converted))
}

func CheckSeverity(text string) error {
	if _, err := finding.NewSeverity(text); err != nil {
		return fmt.Errorf("severity: %w", err)
	}
	return nil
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
