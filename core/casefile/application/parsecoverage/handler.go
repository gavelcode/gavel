package parsecoverage

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type Handler struct {
	parsers map[string]Parser
	code    SourceCode
	now     func() time.Time
}

func NewHandler(parsers map[string]Parser, code SourceCode) *Handler {
	if len(parsers) == 0 {
		panic("coverage: at least one parser must be registered")
	}
	if code == nil {
		panic("coverage: source code must not be nil")
	}
	copied := make(map[string]Parser, len(parsers))
	for k, v := range parsers {
		copied[k] = v
	}
	return &Handler{parsers: copied, code: code, now: func() time.Time { return time.Now().UTC() }}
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

	reported := make([]coverage.File, 0, len(parsed.Files))
	for _, file := range parsed.Files {
		if file.FromBuildOutput && !h.holdsSource(query.Workspace(), file.Path) {
			continue
		}
		reported = append(reported, file.toDomain(coverage.NewFilePath(file.Path).Language()))
	}
	counted, err := services.CountedFiles(
		sourcesIn{workspace: query.Workspace(), code: h.code},
		reported,
		coverage.LanguagesOf(query.DeclaredLanguages()),
	)
	if err != nil {
		return Result{}, fmt.Errorf("count the files of the coverage: %w", err)
	}

	perLine := make(map[string]map[int]int)
	var listed []coverage.File
	for _, file := range counted {
		lines := file.Lines()
		if len(lines) == 0 {
			continue
		}
		if _, err := casefilevo.NewSourcePath(file.Path()); err != nil {
			continue
		}
		perLine[file.Path()] = lines
		listed = append(listed, file)
	}

	content, err := coverage.NewContentOf(counted...)
	if err != nil {
		return Result{}, fmt.Errorf("build coverage content: %w", err)
	}

	evDTO, err := evidencedto.FromContent(evidence.SubtypeCoverage, query.Source(), content, h.now())
	if err != nil {
		return Result{}, fmt.Errorf("build evidence: %w", err)
	}
	if evDTO.Coverage != nil {
		evDTO.Coverage.ByFile = evidencedto.FileCoverageOf(listed)
	}

	return Result{Evidence: evDTO, Percent: content.Percent(), Measured: content.Measured(), Lines: perLine}, nil
}

func (h *Handler) holdsSource(workspace, file string) bool {
	return workspace != "" && h.code.HoldsFile(workspace, file)
}

type sourcesIn struct {
	workspace string
	code      SourceCode
}

func (s sourcesIn) DeclaresItselfGenerated(file string) (bool, error) {
	generated, err := s.code.DeclaresItselfGenerated(s.workspace, file)
	if err != nil {
		return false, fmt.Errorf("source %s: %w", file, err)
	}
	return generated, nil
}

func (s sourcesIn) TestLinesOf(file string) ([]int, error) {
	if s.workspace == "" {
		return nil, nil
	}
	lines, err := s.code.TestLinesOf(s.workspace, file)
	if err != nil {
		return nil, fmt.Errorf("source %s: %w", file, err)
	}
	return lines, nil
}

func (s sourcesIn) ExecutableLinesOf(file string) ([]int, error) {
	if s.workspace == "" {
		return nil, nil
	}
	lines, err := s.code.ExecutableLinesOf(s.workspace, file)
	if err != nil {
		return nil, fmt.Errorf("source %s: %w", file, err)
	}
	return lines, nil
}
