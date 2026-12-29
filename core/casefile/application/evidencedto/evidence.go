package evidencedto

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
)

type Evidence struct {
	ID              string
	Subtype         string
	Source          string
	CollectedAt     time.Time
	Findings        []Finding
	Coverage        *Coverage
	NewCodeCoverage *NewCodeCoverage
	License         *License
	Architecture    *Architecture
	ToolExecution   *ToolExecution
}

func FromContent(subtype evidence.Subtype, source string, content evidence.Content, collectedAt time.Time) (Evidence, error) {
	named, err := evidence.NewSource(source)
	if err != nil {
		return Evidence{}, fmt.Errorf("evidence source: %w", err)
	}
	if content == nil {
		return Evidence{}, fmt.Errorf("%w: content must not be nil", evidence.ErrInvalidEvidence)
	}
	if content.Subtype() != subtype {
		return Evidence{}, fmt.Errorf("%w: content subtype %q does not match expected subtype %q", evidence.ErrInvalidEvidence, content.Subtype(), subtype)
	}
	if collectedAt.IsZero() {
		return Evidence{}, fmt.Errorf("%w: collected_at must not be zero", evidence.ErrInvalidEvidence)
	}
	out := Evidence{
		ID:          casefileagg.NewEvidenceID(uuid.New()).String(),
		Subtype:     subtype.String(),
		Source:      named.String(),
		CollectedAt: collectedAt,
	}
	switch content := content.(type) {
	case finding.Content:
		out.Findings = fromDomainFindings(content.Findings())
	case coverage.Content:
		cov := fromDomainCoverage(content)
		out.Coverage = &cov
	case license.Content:
		lic := fromDomainLicense(content)
		out.License = &lic
	case coverage.PatchContent:
		ncc := fromDomainNewCodeCoverage(content)
		out.NewCodeCoverage = &ncc
	case architecture.Content:
		arch := fromDomainArchitecture(content)
		out.Architecture = &arch
	case toolexecution.Content:
		exec := fromDomainToolExecution(content)
		out.ToolExecution = &exec
	}
	return out, nil
}

func EvidenceToDomain(input Evidence) (casefileagg.Evidence, error) {
	subtype, err := evidence.NewSubtype(input.Subtype)
	if err != nil {
		return casefileagg.Evidence{}, fmt.Errorf("evidence subtype: %w", err)
	}
	if held := input.contents(); len(held) > 1 {
		return casefileagg.Evidence{}, fmt.Errorf("%w: an evidence has exactly one content, that of its subtype; got %s", ErrIncompatibleEvidence, strings.Join(held, ", "))
	}
	content, err := toDomainContent(subtype, input)
	if err != nil {
		return casefileagg.Evidence{}, err
	}
	source, err := evidence.NewSource(input.Source)
	if err != nil {
		return casefileagg.Evidence{}, fmt.Errorf("evidence source: %w", err)
	}
	if input.ID == "" {
		return wrapEvidence(casefileagg.NewEvidence(subtype, source, content, input.CollectedAt))
	}
	id, err := casefileagg.ParseEvidenceID(input.ID)
	if err != nil {
		return casefileagg.Evidence{}, fmt.Errorf("evidence id: %w", err)
	}
	return wrapEvidence(casefileagg.ReconstituteEvidence(id, subtype, source, content, input.CollectedAt))
}

func (input Evidence) contents() []string {
	var held []string
	if input.Findings != nil {
		held = append(held, "findings")
	}
	if input.Coverage != nil {
		held = append(held, "coverage")
	}
	if input.NewCodeCoverage != nil {
		held = append(held, "new_code_coverage")
	}
	if input.License != nil {
		held = append(held, "license")
	}
	if input.Architecture != nil {
		held = append(held, "architecture")
	}
	if input.ToolExecution != nil {
		held = append(held, "tool_execution")
	}
	return held
}

func wrapEvidence(built casefileagg.Evidence, err error) (casefileagg.Evidence, error) {
	if err != nil {
		return casefileagg.Evidence{}, fmt.Errorf("build the evidence: %w", err)
	}
	return built, nil
}

func toDomainContent(subtype evidence.Subtype, input Evidence) (evidence.Content, error) {
	switch subtype {
	case evidence.SubtypeCoverage:
		if input.Coverage == nil {
			return nil, fmt.Errorf("%w: coverage subtype requires coverage payload", ErrIncompatibleEvidence)
		}
		return toDomainCoverage(*input.Coverage)
	case evidence.SubtypeLicense:
		if input.License == nil {
			return nil, fmt.Errorf("%w: license subtype requires license payload", ErrIncompatibleEvidence)
		}
		return toDomainLicense(*input.License)
	case evidence.SubtypeNewCodeCoverage:
		if input.NewCodeCoverage == nil {
			return nil, fmt.Errorf("%w: new_code_coverage subtype requires new_code_coverage payload", ErrIncompatibleEvidence)
		}
		return toDomainNewCodeCoverage(*input.NewCodeCoverage)
	case evidence.SubtypeArchitecture:
		if input.Architecture == nil {
			return nil, fmt.Errorf("%w: architecture subtype requires architecture payload", ErrIncompatibleEvidence)
		}
		return toDomainArchitecture(*input.Architecture)
	case evidence.SubtypeToolExecution:
		if input.ToolExecution == nil {
			return nil, fmt.Errorf("%w: tool_execution subtype requires tool_execution payload", ErrIncompatibleEvidence)
		}
		return toDomainToolExecution(*input.ToolExecution)
	default:
		if input.Findings == nil {
			return nil, fmt.Errorf("%w: %s subtype requires findings payload (an empty list is valid)", ErrIncompatibleEvidence, subtype)
		}
		findings, err := toDomainFindings(input.Findings)
		if err != nil {
			return nil, err
		}
		content, err := finding.NewContent(subtype, findings)
		if err != nil {
			return nil, fmt.Errorf("%s evidence: %w", subtype, err)
		}
		return content, nil
	}
}
