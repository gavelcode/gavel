package measurenewcode

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type Handler struct {
	parser PerLineParser
	code   SourceCode
	now    func() time.Time
}

func NewHandler(parser PerLineParser, code SourceCode) *Handler {
	if parser == nil {
		panic("measurenewcode: parser must not be nil")
	}
	if code == nil {
		panic("measurenewcode: source code must not be nil")
	}
	return &Handler{parser: parser, code: code, now: func() time.Time { return time.Now().UTC() }}
}

func (h *Handler) Execute(_ context.Context, query Query) (Result, error) {
	perLine, err := h.parser.ParsePerLine(query.RawLCOV())
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrParseFailed, err)
	}

	patch, err := coverage.NewPatchContentFromChanges(h.executableChanges(query, perLine), perLine)
	if err != nil {
		return Result{}, fmt.Errorf("compute patch coverage: %w", err)
	}

	evidence := evidencedto.Evidence{
		Subtype:     "new_code_coverage",
		Source:      "gavel",
		CollectedAt: h.now(),
		NewCodeCoverage: &evidencedto.NewCodeCoverage{
			CoveredLines:    patch.CoveredLines(),
			CoverableLines:  patch.CoverableLines(),
			UnmeasuredFiles: patch.UnmeasuredFiles(),
		},
	}
	return Result{Evidence: evidence, Percent: patch.Percent()}, nil
}

type changedSourcesIn struct {
	workspace string
	code      SourceCode
}

func (s changedSourcesIn) LanguageOf(file string) coverage.Language {
	return coverage.NewLanguage(s.code.LanguageOf(file))
}
func (s changedSourcesIn) ExecutableLines(file string, lines []int) []int {
	return s.code.ExecutableLines(s.workspace, file, lines)
}

func (h *Handler) executableChanges(query Query, perLine map[string]map[int]int) map[string][]int {
	owner := func(file string) (string, bool) { return h.code.PackageOf(query.Workspace(), file) }
	belongsToProject := func(file string) bool { return query.Scope().HasFile(file, owner) }
	return services.ExecutableChanges(changedSourcesIn{workspace: query.Workspace(), code: h.code}, belongsToProject, query.ChangedLines(), perLine, coverage.LanguagesOf(query.DeclaredLanguages()))
}
