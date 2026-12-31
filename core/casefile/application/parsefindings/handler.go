package parsefindings

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

type Handler struct {
	parsers map[string]Parser
	now     func() time.Time
}

func NewHandler(parsers map[string]Parser) *Handler {
	if len(parsers) == 0 {
		panic("findings: at least one parser must be registered")
	}
	copied := make(map[string]Parser, len(parsers))
	for k, v := range parsers {
		copied[k] = v
	}
	return &Handler{parsers: copied, now: func() time.Time { return time.Now().UTC() }}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	parser, ok := h.parsers[query.Format()]
	if !ok {
		return Result{}, fmt.Errorf("%w: %q", ErrUnknownFormat, query.Format())
	}

	parsed, err := parser.Parse(ctx, query.Data())
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrParseFailed, err)
	}

	findings, err := toDomainFindings(query.Source(), query.Provenance(), parsed)
	if err != nil {
		return Result{}, fmt.Errorf("build findings: %w", err)
	}

	content, err := finding.NewContent(query.Subtype(), findings)
	if err != nil {
		return Result{}, fmt.Errorf("build findings content: %w", err)
	}

	built, err := evidencedto.FromContent(query.Subtype(), query.Source(), content, h.now())
	if err != nil {
		return Result{}, fmt.Errorf("build evidence: %w", err)
	}

	return Result{Evidence: built}, nil
}

func toDomainFindings(tool string, provenance evidence.Provenance, parsed []Parsed) ([]finding.Finding, error) {
	reports := make([]finding.Reported, 0, len(parsed))
	for _, p := range parsed {
		place := finding.PlaceOf(p.Line, p.LineText, p.ToolFingerprint)
		reports = append(reports, finding.ReportedBy(p.Driver, p.RuleID, p.FilePath, place, p.Column, p.Message, p.Severity))
	}
	reports = finding.Collapse(reports)

	identities := make([]finding.FingerprintID, 0, len(reports))
	for _, r := range reports {
		identities = append(identities, r.Identity())
	}
	identities = finding.Numbered(identities)

	findings := make([]finding.Finding, 0, len(reports))
	for index, r := range reports {
		fingerprint, err := scopeFingerprint(tool, provenance, identities[index])
		if err != nil {
			return nil, fmt.Errorf("finding %d: %w", index, err)
		}
		f, err := finding.NewFinding(tool, r.Rule(), r.Severity(), r.File(), r.Line(), r.Message(), fingerprint)
		if err != nil {
			return nil, fmt.Errorf("finding %d: %w", index, err)
		}
		findings = append(findings, f.WithProvenance(provenance))
	}
	return findings, nil
}

func scopeFingerprint(tool string, provenance evidence.Provenance, fingerprint finding.FingerprintID) (finding.FingerprintID, error) {
	if !provenance.IsBridge() {
		return fingerprint, nil
	}
	scoped, err := finding.BridgeIdentityOf(tool, fingerprint)
	if err != nil {
		return finding.FingerprintID{}, fmt.Errorf("scope the fingerprint of %s: %w", tool, err)
	}
	return scoped, nil
}
