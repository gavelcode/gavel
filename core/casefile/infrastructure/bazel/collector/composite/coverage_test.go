package composite_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector/composite"
)

var _ collectevidence.CoverageCollector = (*composite.CoverageCollector)(nil)

type fakeCoverageCollector struct {
	data    []byte
	warning collectevidence.CoverageWarning
	tests   collectevidence.TestOutcome
	err     error
	options collectevidence.CoverageOptions
	calls   int
}

func (f *fakeCoverageCollector) CollectCoverage(_ context.Context, _ string, _ []string, _ []string, _ []string, options collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	f.options = options
	f.calls++
	return collectevidence.CoverageResult{Data: f.data, Warning: f.warning, Tests: f.tests}, f.err
}

func TestCompositePrimaryReturnsData(t *testing.T) {
	lcov := []byte("SF:src/main.ts\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")
	primary := &fakeCoverageCollector{data: lcov}
	fallback := &fakeCoverageCollector{data: []byte("should not be used")}

	collector := composite.NewCoverageCollector(primary, fallback)

	res, err := collector.CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, lcov, res.Data)
}

const (
	goLCOV         = "SF:server/main.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n"
	typeScriptLCOV = "SF:web/src/app.tsx\nDA:1,1\nDA:2,0\nLF:2\nLH:1\nend_of_record\n"
)

func collectOverGoAndTypeScript(t *testing.T, primary, fallback *fakeCoverageCollector) collectevidence.CoverageResult {
	t.Helper()
	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//..."}, []string{"go", "typescript"}, nil, collectevidence.CoverageOptions{})
	require.NoError(t, err)
	return res
}

func TestCompositeRunsVitestToo_WhenBazelMeasuredNoTypeScriptFile(t *testing.T) {
	primary := &fakeCoverageCollector{data: []byte(goLCOV)}
	fallback := &fakeCoverageCollector{data: []byte(typeScriptLCOV)}

	res := collectOverGoAndTypeScript(t, primary, fallback)

	assert.Equal(t, 1, fallback.calls)
	assert.Contains(t, string(res.Data), "SF:server/main.go")
	assert.Contains(t, string(res.Data), "SF:web/src/app.tsx")
}

func TestCompositeDoesNotRunVitestWhenBazelMeasuredALineOfAScriptFile(t *testing.T) {
	for _, extension := range []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs"} {
		t.Run(extension, func(t *testing.T) {
			primary := &fakeCoverageCollector{data: []byte("SF:web/src/app" + extension + "\nDA:1,1\nend_of_record\n")}
			fallback := &fakeCoverageCollector{data: []byte("should not be used")}

			res := collectOverGoAndTypeScript(t, primary, fallback)

			assert.Zero(t, fallback.calls)
			assert.Equal(t, primary.data, res.Data)
		})
	}
}

func TestCompositeRunsVitestWhenBazelListedAScriptFileWithoutMeasuringALine(t *testing.T) {
	primary := &fakeCoverageCollector{data: []byte(goLCOV + "SF:web/src/empty.ts\nLF:0\nLH:0\nend_of_record\n")}
	fallback := &fakeCoverageCollector{data: []byte(typeScriptLCOV)}

	res := collectOverGoAndTypeScript(t, primary, fallback)

	assert.Equal(t, 1, fallback.calls)
	assert.Contains(t, string(res.Data), "SF:web/src/app.tsx")
}

func TestCompositeTakesTheWorstTestOutcomeOfBazelAndVitestOverGoAndTypeScript(t *testing.T) {
	primary := &fakeCoverageCollector{data: []byte(goLCOV), tests: collectevidence.TestsPassed}
	fallback := &fakeCoverageCollector{data: []byte(typeScriptLCOV), tests: collectevidence.TestsFailed, warning: collectevidence.CoverageWarningTestsFailed}

	res := collectOverGoAndTypeScript(t, primary, fallback)

	assert.Equal(t, collectevidence.TestsFailed, res.Tests)
	assert.Equal(t, collectevidence.CoverageWarningTestsFailed, res.Warning)
}

func TestCompositeKeepsTheWarningOfBazelWhenVitestHasNone(t *testing.T) {
	primary := &fakeCoverageCollector{data: []byte(goLCOV), tests: collectevidence.TestsIncomplete, warning: collectevidence.CoverageWarningPartial}
	fallback := &fakeCoverageCollector{data: []byte(typeScriptLCOV), tests: collectevidence.TestsPassed}

	res := collectOverGoAndTypeScript(t, primary, fallback)

	assert.Equal(t, collectevidence.TestsIncomplete, res.Tests)
	assert.Equal(t, collectevidence.CoverageWarningPartial, res.Warning)
}

func TestCompositeKeepsTheReportOfBazelWhenVitestHasNothingToSay(t *testing.T) {
	primary := &fakeCoverageCollector{data: []byte(goLCOV), tests: collectevidence.TestsPassed}
	fallback := &fakeCoverageCollector{}

	res := collectOverGoAndTypeScript(t, primary, fallback)

	assert.Equal(t, primary.data, res.Data)
	assert.Equal(t, collectevidence.TestsPassed, res.Tests)
}

func TestCompositeFallbackWhenPrimaryEmpty(t *testing.T) {
	vitestLCOV := []byte("SF:src/app.tsx\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")
	primary := &fakeCoverageCollector{data: nil}
	fallback := &fakeCoverageCollector{data: vitestLCOV}

	collector := composite.NewCoverageCollector(primary, fallback)

	res, err := collector.CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, vitestLCOV, res.Data)
}

func TestCompositeNoFallbackWithoutTypeScript(t *testing.T) {
	primary := &fakeCoverageCollector{data: nil}
	fallback := &fakeCoverageCollector{data: []byte("should not be used")}

	collector := composite.NewCoverageCollector(primary, fallback)

	res, err := collector.CollectCoverage(context.Background(), "/ws", []string{"//core/..."}, []string{"go"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Nil(t, res.Data)
}

func TestCompositePrimaryError(t *testing.T) {
	primary := &fakeCoverageCollector{err: fmt.Errorf("bazel failed")}
	fallback := &fakeCoverageCollector{data: []byte("fallback")}

	coll := composite.NewCoverageCollector(primary, fallback)

	_, err := coll.CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel failed")
}

func TestCompositeNilFallback(t *testing.T) {
	primary := &fakeCoverageCollector{data: nil}

	coll := composite.NewCoverageCollector(primary, nil)

	res, err := coll.CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Nil(t, res.Data)
}

func TestCompositeFallbackError_ReturnsPrimaryData(t *testing.T) {
	emptyCov := []byte("SF:test.py\nLF:0\nLH:0\nend_of_record\n")
	primary := &fakeCoverageCollector{data: emptyCov}
	fallback := &fakeCoverageCollector{err: fmt.Errorf("vitest failed")}

	coll := composite.NewCoverageCollector(primary, fallback)

	res, err := coll.CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, emptyCov, res.Data)
}

func TestCompositeFallbackReturnsNil_ReturnsPrimaryData(t *testing.T) {
	emptyCov := []byte("SF:test.py\nLF:0\nLH:0\nend_of_record\n")
	primary := &fakeCoverageCollector{data: emptyCov}
	fallback := &fakeCoverageCollector{data: nil}

	coll := composite.NewCoverageCollector(primary, fallback)

	res, err := coll.CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, emptyCov, res.Data)
}

func TestCompositeFallbackOnZeroCoverage(t *testing.T) {
	emptyCov := []byte("SF:test.py\nLF:0\nLH:0\nend_of_record\n")
	vitestLCOV := []byte("SF:src/app.tsx\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")
	primary := &fakeCoverageCollector{data: emptyCov}
	fallback := &fakeCoverageCollector{data: vitestLCOV}

	collector := composite.NewCoverageCollector(primary, fallback)

	res, err := collector.CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, vitestLCOV, res.Data)
}

func TestCompositeKeepsThePrimaryWarningWhenThereIsNoFallback(t *testing.T) {
	primary := &fakeCoverageCollector{warning: collectevidence.CoverageWarningTestsFailed}

	res, err := composite.NewCoverageCollector(primary, nil).CollectCoverage(context.Background(), "/ws", []string{"//core/..."}, []string{"go"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.CoverageWarningTestsFailed, res.Warning)
}

func TestCompositeKeepsThePrimaryWarningWhenTheFallbackFindsNothing(t *testing.T) {
	primary := &fakeCoverageCollector{warning: collectevidence.CoverageWarningNoTests}
	fallback := &fakeCoverageCollector{}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.CoverageWarningNoTests, res.Warning)
}

func TestCompositeDropsThePrimaryWarningWhenTheFallbackSuppliesCoverage(t *testing.T) {
	primary := &fakeCoverageCollector{warning: collectevidence.CoverageWarningTestsFailed}
	fallback := &fakeCoverageCollector{data: []byte("SF:a.ts\nDA:1,1\nend_of_record\n")}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.NotNil(t, res.Data)
	assert.Equal(t, collectevidence.CoverageWarningNone, res.Warning)
}

func TestCompositeKeepsTheTestOutcomeWhenTheFallbackSuppliesCoverage(t *testing.T) {
	primary := &fakeCoverageCollector{tests: collectevidence.TestsFailed}
	fallback := &fakeCoverageCollector{data: []byte("SF:a.ts\nDA:1,1\nend_of_record\n")}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.NotNil(t, res.Data)
	assert.Equal(t, collectevidence.TestsFailed, res.Tests)
}

func TestCompositeHandsTheOptionsToThePrimaryCollector(t *testing.T) {
	primary := &fakeCoverageCollector{data: []byte("DA:1,1\n")}
	options := collectevidence.CoverageOptions{TestSizeFilters: "small,large", TestTagFilters: "-slow", InstrumentationFilter: "//app/..."}

	_, err := composite.NewCoverageCollector(primary, nil).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"go"}, nil, options)

	require.NoError(t, err)
	assert.Equal(t, options, primary.options)
}

func TestCompositeTakesTheWorstTestOutcomeAndTheWarningWhenVitestFailsWithCoverage(t *testing.T) {
	primary := &fakeCoverageCollector{tests: collectevidence.TestsPassed}
	fallback := &fakeCoverageCollector{data: []byte("SF:a.ts\nDA:1,1\nend_of_record\n"), tests: collectevidence.TestsFailed, warning: collectevidence.CoverageWarningTestsFailed}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.NotNil(t, res.Data)
	assert.Equal(t, collectevidence.TestsFailed, res.Tests)
	assert.Equal(t, collectevidence.CoverageWarningTestsFailed, res.Warning)
}

func TestCompositeReportsAVitestFailureThatLeftNoCoverage(t *testing.T) {
	primary := &fakeCoverageCollector{tests: collectevidence.TestsPassed}
	fallback := &fakeCoverageCollector{tests: collectevidence.TestsFailed, warning: collectevidence.CoverageWarningTestsFailed}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Nil(t, res.Data)
	assert.Equal(t, collectevidence.TestsFailed, res.Tests)
	assert.Equal(t, collectevidence.CoverageWarningTestsFailed, res.Warning)
}

func TestCompositeReportsAnIncompleteVitestRun(t *testing.T) {
	primary := &fakeCoverageCollector{}
	fallback := &fakeCoverageCollector{tests: collectevidence.TestsIncomplete, warning: collectevidence.CoverageWarningPartial}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.TestsIncomplete, res.Tests)
	assert.Equal(t, collectevidence.CoverageWarningPartial, res.Warning)
}

func TestCompositeKeepsThePrimaryWarningWhenVitestFailsWithoutCoverage(t *testing.T) {
	primary := &fakeCoverageCollector{tests: collectevidence.TestsIncomplete, warning: collectevidence.CoverageWarningPartial}
	fallback := &fakeCoverageCollector{tests: collectevidence.TestsFailed, warning: collectevidence.CoverageWarningTestsFailed}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.TestsFailed, res.Tests)
	assert.Equal(t, collectevidence.CoverageWarningPartial, res.Warning)
}

func TestCompositeKeepsThePrimaryOutcomeWhenTheProjectDoesNotUseVitest(t *testing.T) {
	primary := &fakeCoverageCollector{tests: collectevidence.TestsPassed, warning: collectevidence.CoverageWarningNone}
	fallback := &fakeCoverageCollector{}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.TestsPassed, res.Tests)
}

func TestCompositeLetsVitestPassedAnUnrunBazel(t *testing.T) {
	primary := &fakeCoverageCollector{}
	fallback := &fakeCoverageCollector{data: []byte("SF:a.ts\nDA:1,1\nend_of_record\n"), tests: collectevidence.TestsPassed}

	res, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(context.Background(), "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.TestsPassed, res.Tests)
}

func TestCompositeStopsWhenTheContextIsCancelledDuringVitest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	primary := &fakeCoverageCollector{}
	fallback := &cancellingCollector{cancel: cancel}

	_, err := composite.NewCoverageCollector(primary, fallback).CollectCoverage(ctx, "/ws", []string{"//app/..."}, []string{"typescript"}, nil, collectevidence.CoverageOptions{})

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

type cancellingCollector struct{ cancel context.CancelFunc }

func (c *cancellingCollector) CollectCoverage(ctx context.Context, _ string, _ []string, _ []string, _ []string, _ collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	c.cancel()
	return collectevidence.CoverageResult{}, fmt.Errorf("run vitest: %w", ctx.Err())
}
