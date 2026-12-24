package parsecoverage

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

const fallbackLanguage = "other"

var measuredByTheirToolLanguages = []string{"typescript", "javascript"}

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

	counted := h.countedFiles(query, parsed.Files)
	perLine := make(map[string]map[int]int)
	var untested []string
	for _, file := range counted.files {
		if len(file.Lines) > 0 {
			perLine[file.Path] = file.Lines
		}
	}
	for _, file := range counted.withoutLines {
		perLine[file.Path] = file.Lines
	}

	all := append(slices.Clone(counted.files), counted.withoutLines...)
	for _, file := range all {
		if notRunByAnyTest(file) {
			untested = append(untested, file.Path)
		}
	}
	sort.Strings(untested)
	totals, err := h.tally(all)
	if err != nil {
		return Result{}, err
	}

	content, err := coverage.NewContent(totals.total, totals.covered, totals.byLanguage, coverage.Untested(untested...))
	if err != nil {
		return Result{}, fmt.Errorf("build coverage content: %w", err)
	}

	ev, err := evidence.NewEvidence(evidence.SubtypeCoverage, query.Source(), content, h.now())
	if err != nil {
		return Result{}, fmt.Errorf("build evidence: %w", err)
	}

	evDTO := evidencedto.EvidenceFromDomain(ev)
	if evDTO.Coverage != nil {
		evDTO.Coverage.ByFile = evidencedto.FileCoverageFromPerLine(perLine)
	}

	return Result{Evidence: evDTO, Percent: content.Percent()}, nil
}

func notRunByAnyTest(file File) bool {
	if file.Path == "" {
		return false
	}
	total, covered := file.TotalLines, file.CoveredLines
	if len(file.Lines) > 0 {
		total, covered = len(file.Lines), 0
		for _, hits := range file.Lines {
			if hits > 0 {
				covered++
			}
		}
	}
	return total > 0 && covered == 0
}

type countedFiles struct {
	files        []File
	withoutLines []File
}

func (h *Handler) countedFiles(query Query, files []File) countedFiles {
	var counted countedFiles
	measured := make(map[string]bool)
	var lineless []File
	for _, file := range files {
		if file.Path != "" && !h.code.CountsAsSource(query.Workspace(), file.Path) {
			continue
		}
		if !file.HasLines() {
			lineless = append(lineless, file)
			continue
		}
		counted.files = append(counted.files, file)
		measured[h.languageOf(file.Path)] = true
	}
	if len(counted.files) == 0 || query.Workspace() == "" {
		return counted
	}
	declared := make(map[string]bool, len(query.DeclaredLanguages()))
	for _, name := range query.DeclaredLanguages() {
		declared[name] = true
	}
	for _, file := range lineless {
		name := h.code.LanguageOf(file.Path)
		if name == "" || slices.Contains(measuredByTheirToolLanguages, name) || (!measured[name] && !declared[name]) {
			continue
		}
		executable := h.code.ExecutableLinesOf(query.Workspace(), file.Path)
		if len(executable) == 0 {
			continue
		}
		lines := make(map[int]int, len(executable))
		for _, line := range executable {
			lines[line] = 0
		}
		counted.withoutLines = append(counted.withoutLines, File{Path: file.Path, Lines: lines})
	}
	return counted
}

func (h *Handler) languageOf(path string) string {
	if path == "" {
		return ""
	}
	if name := h.code.LanguageOf(path); name != "" {
		return name
	}
	return fallbackLanguage
}

type totals struct {
	total      int
	covered    int
	byLanguage []coverage.LanguageStats
}

type languageTotals struct {
	total   int
	covered int
}

func (h *Handler) tally(files []File) (totals, error) {
	var result totals
	perLanguage := make(map[string]*languageTotals)
	for _, file := range files {
		total, covered := file.TotalLines, file.CoveredLines
		if len(file.Lines) > 0 {
			total, covered = len(file.Lines), 0
			for _, hits := range file.Lines {
				if hits > 0 {
					covered++
				}
			}
		}
		result.total += total
		result.covered += covered
		name := h.languageOf(file.Path)
		if name == "" {
			continue
		}
		if perLanguage[name] == nil {
			perLanguage[name] = &languageTotals{}
		}
		perLanguage[name].total += total
		perLanguage[name].covered += covered
	}
	names := make([]string, 0, len(perLanguage))
	for name := range perLanguage {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		lang, err := language.NewLanguage(name)
		if err != nil {
			return totals{}, fmt.Errorf("language %q: %w", name, err)
		}
		stats, err := coverage.NewLanguageStats(lang, perLanguage[name].total, perLanguage[name].covered)
		if err != nil {
			return totals{}, fmt.Errorf("language %q: %w", name, err)
		}
		result.byLanguage = append(result.byLanguage, stats)
	}
	return result, nil
}
