package parsecoverage

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type Handler struct {
	parsers map[string]Parser
	now     func() time.Time
}

func NewHandler(parsers map[string]Parser) *Handler {
	if len(parsers) == 0 {
		panic("coverage: at least one parser must be registered")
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

	content, err := coverage.NewContent(parsed.TotalLines, parsed.CoveredLines, parsed.ByLanguage)
	if err != nil {
		return Result{}, fmt.Errorf("build coverage content: %w", err)
	}

	ev, err := evidence.NewEvidence(evidence.SubtypeCoverage, query.Source(), content, h.now())
	if err != nil {
		return Result{}, fmt.Errorf("build evidence: %w", err)
	}

	evDTO := evidencedto.EvidenceFromDomain(ev)
	if evDTO.Coverage != nil {
		evDTO.Coverage.ByFile = parsed.ByFile
	}

	return Result{Evidence: evDTO, Percent: content.Percent()}, nil
}
