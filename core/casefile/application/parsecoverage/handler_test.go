package parsecoverage_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func TestHandlerExecuteSuccessfulIngest(t *testing.T) {
	parser := &fakeParser{parsed: parsecoverage.Parsed{
		TotalLines:   100,
		CoveredLines: 80,
		ByLanguage:   []coverage.LanguageStats{validLanguageCoverage(t, "go", 100, 80)},
	}}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	query := mustQuery(t, []byte("TN:\n"), "lcov", "go-test")
	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, parser.calls)
	assert.Equal(t, evidence.SubtypeCoverage.String(), result.Evidence.Subtype)
	assert.Equal(t, "go-test", result.Evidence.Source)

	require.NotNil(t, result.Evidence.Coverage)
	assert.Equal(t, 100, result.Evidence.Coverage.TotalLines)
	assert.Equal(t, 80, result.Evidence.Coverage.CoveredLines)
	require.Len(t, result.Evidence.Coverage.ByLanguage, 1)
}

func TestHandlerExecuteReportsThePercentOfCoveredLines(t *testing.T) {
	parser := &fakeParser{parsed: parsecoverage.Parsed{TotalLines: 200, CoveredLines: 50}}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	result, err := handler.Execute(context.Background(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"))

	require.NoError(t, err)
	assert.InDelta(t, 25.0, result.Percent, 0.001)
}

func TestHandlerExecuteReportsZeroPercentWithoutLines(t *testing.T) {
	parser := &fakeParser{parsed: parsecoverage.Parsed{}}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	result, err := handler.Execute(context.Background(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"))

	require.NoError(t, err)
	assert.Zero(t, result.Percent)
}

func TestHandlerExecuteUnknownFormat(t *testing.T) {
	parser := &fakeParser{}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	query := mustQuery(t, []byte("X"), "cobertura", "go-test")
	_, err := handler.Execute(context.Background(), query)

	require.Error(t, err)
	require.ErrorIs(t, err, parsecoverage.ErrUnknownFormat)
	assert.Equal(t, 0, parser.calls)
}

func TestHandlerExecuteParserError(t *testing.T) {
	boom := errors.New("boom")
	parser := &fakeParser{err: boom}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	query := mustQuery(t, []byte("TN:\n"), "lcov", "go-test")
	_, err := handler.Execute(context.Background(), query)

	require.Error(t, err)
	require.ErrorIs(t, err, parsecoverage.ErrParseFailed)
	require.ErrorIs(t, err, boom)
}

func TestHandlerExecuteInvalidCoverageRejected(t *testing.T) {
	parser := &fakeParser{parsed: parsecoverage.Parsed{
		TotalLines:   10,
		CoveredLines: 50,
	}}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	query := mustQuery(t, []byte("TN:\n"), "lcov", "go-test")
	_, err := handler.Execute(context.Background(), query)

	require.Error(t, err)
}

func TestHandlerExecuteEmptyCoverageProducesValidEvidence(t *testing.T) {
	parser := &fakeParser{parsed: parsecoverage.Parsed{}}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	query := mustQuery(t, []byte("TN:\n"), "lcov", "go-test")
	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	require.NotNil(t, result.Evidence.Coverage)
	assert.Equal(t, 0, result.Evidence.Coverage.TotalLines)
	assert.Equal(t, 0, result.Evidence.Coverage.CoveredLines)
}

func TestHandlerExecuteDispatchesByFormat(t *testing.T) {
	lcovParser := &fakeParser{parsed: parsecoverage.Parsed{TotalLines: 1, CoveredLines: 1}}
	cobParser := &fakeParser{}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{
		"lcov":      lcovParser,
		"cobertura": cobParser,
	})

	query := mustQuery(t, []byte("TN:\n"), "lcov", "go-test")
	_, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)

	assert.Equal(t, 1, lcovParser.calls)
	assert.Equal(t, 0, cobParser.calls)
}

func TestHandlerExecuteByFileFlowsThrough(t *testing.T) {
	parser := &fakeParser{parsed: parsecoverage.Parsed{
		TotalLines:   100,
		CoveredLines: 80,
		ByLanguage:   []coverage.LanguageStats{validLanguageCoverage(t, "go", 100, 80)},
		ByFile: []evidencedto.FileCoverage{
			{FilePath: "src/main.go", Covered: []int{1, 3, 5}, Uncovered: []int{2, 4}},
			{FilePath: "src/util.go", Covered: []int{10}, Uncovered: []int{11}},
		},
	}}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	query := mustQuery(t, []byte("TN:\n"), "lcov", "go-test")
	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	require.NotNil(t, result.Evidence.Coverage)
	require.Len(t, result.Evidence.Coverage.ByFile, 2)
	assert.Equal(t, "src/main.go", result.Evidence.Coverage.ByFile[0].FilePath)
	assert.Equal(t, []int{1, 3, 5}, result.Evidence.Coverage.ByFile[0].Covered)
	assert.Equal(t, []int{2, 4}, result.Evidence.Coverage.ByFile[0].Uncovered)
	assert.Equal(t, "src/util.go", result.Evidence.Coverage.ByFile[1].FilePath)
}

func TestHandlerExecuteByFileEmptyWhenParserOmits(t *testing.T) {
	parser := &fakeParser{parsed: parsecoverage.Parsed{
		TotalLines:   100,
		CoveredLines: 80,
		ByLanguage:   []coverage.LanguageStats{validLanguageCoverage(t, "go", 100, 80)},
	}}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser})

	query := mustQuery(t, []byte("TN:\n"), "lcov", "go-test")
	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	require.NotNil(t, result.Evidence.Coverage)
	assert.Empty(t, result.Evidence.Coverage.ByFile)
}

func TestNewHandlerRejectsEmptyParsers(t *testing.T) {
	assert.Panics(t, func() {
		parsecoverage.NewHandler(nil)
	})
	assert.Panics(t, func() {
		parsecoverage.NewHandler(map[string]parsecoverage.Parser{})
	})
}

func mustQuery(t *testing.T, data []byte, format, source string) parsecoverage.Query {
	t.Helper()
	query, err := parsecoverage.NewQuery(data, format, source)
	require.NoError(t, err)
	return query
}

func validLanguageCoverage(t *testing.T, langName string, total, covered int) coverage.LanguageStats {
	t.Helper()
	lang, err := language.NewLanguage(langName)
	require.NoError(t, err)
	lc, err := coverage.NewLanguageStats(lang, total, covered)
	require.NoError(t, err)
	return lc
}
