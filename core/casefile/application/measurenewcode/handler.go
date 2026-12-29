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
	code SourceCode
	now  func() time.Time
}

func NewHandler(code SourceCode) *Handler {
	if code == nil {
		panic("measurenewcode: source code must not be nil")
	}
	return &Handler{code: code, now: func() time.Time { return time.Now().UTC() }}
}

func (h *Handler) Execute(_ context.Context, query Query) (Result, error) {
	perLine := query.Lines()

	changes, err := h.executableChanges(query, perLine)
	if err != nil {
		return Result{}, fmt.Errorf("find the executable lines that changed: %w", err)
	}
	patch, err := coverage.NewPatchContentFromChanges(changes, perLine)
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
			UncoveredFiles:  patch.UncoveredFiles(),
		},
	}
	return Result{Evidence: evidence, Percent: patch.Percent(), Measured: patch.CoverableLines() > 0}, nil
}

type changedSourcesIn struct {
	workspace string
	code      SourceCode
}

func (s changedSourcesIn) ExecutableLines(file string, lines []int) ([]int, error) {
	return s.code.ExecutableLines(s.workspace, file, lines)
}

func (h *Handler) executableChanges(query Query, perLine map[string]map[int]int) (map[string][]int, error) {
	owner := func(file string) (string, bool) { return h.code.PackageOf(query.Workspace(), file) }
	belongsToProject := func(file string) bool { return query.Scope().HasFile(file, owner) }
	return services.ExecutableChanges(changedSourcesIn{workspace: query.Workspace(), code: h.code}, belongsToProject, query.ChangedLines(), perLine, coverage.LanguagesOf(query.DeclaredLanguages()))
}
