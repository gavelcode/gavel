package measurenewcode

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type Handler struct {
	parser PerLineParser
	now    func() time.Time
}

func NewHandler(parser PerLineParser) *Handler {
	if parser == nil {
		panic("measurenewcode: parser must not be nil")
	}
	return &Handler{parser: parser, now: func() time.Time { return time.Now().UTC() }}
}

func (h *Handler) Execute(_ context.Context, query Query) (Result, error) {
	perLine, err := h.parser.ParsePerLine(query.RawLCOV())
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrParseFailed, err)
	}

	patch, err := coverage.NewPatchContentFromChanges(query.ChangedLines(), perLine)
	if err != nil {
		return Result{}, fmt.Errorf("compute patch coverage: %w", err)
	}

	evidence := evidencedto.Evidence{
		Subtype:     "new_code_coverage",
		Source:      "gavel",
		CollectedAt: h.now(),
		NewCodeCoverage: &evidencedto.NewCodeCoverage{
			CoveredLines:   patch.CoveredLines(),
			CoverableLines: patch.CoverableLines(),
		},
	}
	return Result{Evidence: evidence, Percent: patch.Percent()}, nil
}
