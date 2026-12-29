package lcov_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
)

func parseData(t *testing.T, data []byte) map[string]parsecoverage.File {
	t.Helper()
	parsed, err := lcov.NewParser().Parse(context.Background(), data)
	require.NoError(t, err)
	files := make(map[string]parsecoverage.File, len(parsed.Files))
	for _, file := range parsed.Files {
		files[file.Path] = file
	}
	return files
}

func TestParseReadsTheLinesOfEachFile(t *testing.T) {
	files := parseData(t, []byte(singleLanguage))

	require.Len(t, files, 2)
	assert.Equal(t, map[int]int{1: 1, 2: 0, 3: 1}, files["src/foo.go"].Lines)
	assert.Equal(t, map[int]int{1: 1}, files["src/bar.go"].Lines)
}

func TestParseKeepsTheSummaryOfAFileThatCameWithoutLines(t *testing.T) {
	files := parseData(t, []byte(severalLanguages))

	require.Len(t, files, 3)
	assert.Empty(t, files["src/main.go"].Lines)
	assert.Equal(t, 10, files["src/main.go"].TotalLines)
	assert.Equal(t, 8, files["src/main.go"].CoveredLines)
	assert.Equal(t, 20, files["src/App.java"].TotalLines)
	assert.Equal(t, 15, files["src/App.java"].CoveredLines)
	assert.Equal(t, 5, files["src/index.ts"].TotalLines)
}

func TestParseReportsAFileWithNothingAtAllWithoutLinesNorTotals(t *testing.T) {
	files := parseData(t, []byte("SF:cmd/main.go\nend_of_record\nSF:a.go\nDA:1,1\nend_of_record\nSF:b.go\nLF:0\nLH:0\nend_of_record\n"))

	require.Len(t, files, 3)
	for _, path := range []string{"cmd/main.go", "b.go"} {
		assert.Empty(t, files[path].Lines, path)
		assert.Zero(t, files[path].TotalLines, path)
	}
	assert.Equal(t, map[int]int{1: 1}, files["a.go"].Lines)
}

func TestParseMalformedCountRejected(t *testing.T) {
	_, err := lcov.NewParser().Parse(context.Background(), []byte(malformedCount))

	require.Error(t, err)
	assert.ErrorIs(t, err, lcov.ErrInvalidLine)
}

func TestParseScannerError(t *testing.T) {
	longLine := make([]byte, 70000)
	for i := range longLine {
		longLine[i] = 'x'
	}
	data := append([]byte("SF:src/foo.go\n"), longLine...)

	_, err := lcov.NewParser().Parse(context.Background(), data)

	require.Error(t, err)
	assert.ErrorIs(t, err, lcov.ErrScanLCOV)
}

func TestParseMalformedHitCountRejected(t *testing.T) {
	data := []byte("SF:src/foo.go\nLF:10\nLH:not-a-number\nend_of_record\n")

	_, err := lcov.NewParser().Parse(context.Background(), data)

	require.Error(t, err)
	assert.ErrorIs(t, err, lcov.ErrInvalidLine)
}

func TestParseMalformedLineRecordRejected(t *testing.T) {
	_, err := lcov.NewParser().Parse(context.Background(), []byte("SF:a.go\nDA:x,1\n"))

	require.ErrorIs(t, err, lcov.ErrInvalidLine)
}

func TestParseEmptyDataHasNoFiles(t *testing.T) {
	parsed, err := lcov.NewParser().Parse(context.Background(), nil)

	require.NoError(t, err)
	assert.Empty(t, parsed.Files)
}

func TestParseWithoutSFRecordsCountsTheSummaryAsAFileWithoutAPath(t *testing.T) {
	files := parseData(t, []byte(withoutSourceFile))

	require.Len(t, files, 1)
	assert.Equal(t, 10, files[""].TotalLines)
	assert.Equal(t, 5, files[""].CoveredLines)
}

func TestParseMergesTheRecordsOfAFileKeepingTheBestHits(t *testing.T) {
	data := []byte(
		"SF:shared.go\nDA:1,10\nDA:2,5\nDA:3,0\nLF:3\nLH:2\nend_of_record\n" +
			"SF:shared.go\nDA:1,0\nDA:2,8\nDA:3,0\nLF:3\nLH:1\nend_of_record\n" +
			"SF:unique.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n",
	)

	files := parseData(t, data)

	require.Len(t, files, 2)
	assert.Equal(t, map[int]int{1: 10, 2: 8, 3: 0}, files["shared.go"].Lines)
	assert.Equal(t, map[int]int{1: 1}, files["unique.go"].Lines)
}

func TestParseTakesTheSummaryOfTheFirstRecordOfAFileOnly(t *testing.T) {
	data := []byte("SF:s.go\nLF:4\nLH:1\nend_of_record\nSF:s.go\nLF:4\nLH:3\nend_of_record\n")

	files := parseData(t, data)

	assert.Equal(t, 4, files["s.go"].TotalLines)
	assert.Equal(t, 1, files["s.go"].CoveredLines)
}

func TestParseIgnoresTheSummaryOfAFileThatHasLines(t *testing.T) {
	files := parseData(t, []byte("SF:a.go\nLF:9\nLH:9\nend_of_record\nSF:a.go\nDA:1,1\nend_of_record\n"))

	assert.Equal(t, map[int]int{1: 1}, files["a.go"].Lines)
}

func TestParseListsTheFilesInPathOrder(t *testing.T) {
	parsed, err := lcov.NewParser().Parse(context.Background(), []byte("SF:b.go\nDA:1,1\nend_of_record\nSF:a.go\nDA:1,1\nend_of_record\n"))

	require.NoError(t, err)
	require.Len(t, parsed.Files, 2)
	assert.Equal(t, "a.go", parsed.Files[0].Path)
	assert.Equal(t, "b.go", parsed.Files[1].Path)
}

const (
	singleLanguage = "TN:\nSF:src/foo.go\nDA:1,1\nDA:2,0\nDA:3,1\nLF:3\nLH:2\nend_of_record\n" +
		"SF:src/bar.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n"
	severalLanguages = "TN:\nSF:src/main.go\nLF:10\nLH:8\nend_of_record\n" +
		"SF:src/App.java\nLF:20\nLH:15\nend_of_record\n" +
		"SF:src/index.ts\nLF:5\nLH:5\nend_of_record\n"
	malformedCount    = "TN:\nSF:src/foo.go\nLF:not-a-number\nLH:1\nend_of_record\n"
	withoutSourceFile = "TN:\nDA:1,1\nLF:10\nLH:5\nend_of_record\n"
)

func TestParseNamesAFileByItsPathInTheWorkspaceWhereverTheBuildRan(t *testing.T) {
	files := parseData(t, []byte("SF:/home/ci/.cache/bazel/abc/sandbox/linux-sandbox/6/execroot/_main/core/a.go\nDA:1,1\nend_of_record\n"))

	require.Len(t, files, 1)
	assert.Equal(t, map[int]int{1: 1}, files["core/a.go"].Lines)
}

func TestParseNamesWhatTheBuildOutputHoldsByItsNameInTheWorkspaceAndSaysSo(t *testing.T) {
	const copied = "/home/ci/.cache/bazel/abc/execroot/_main/bazel-out/k8-fastbuild/bin/apps/web/src/main.ts"
	files := parseData(t, []byte("SF:"+copied+"\nDA:1,1\nend_of_record\n"))

	require.Len(t, files, 1)
	assert.Equal(t, map[int]int{1: 1}, files["apps/web/src/main.ts"].Lines)
	assert.True(t, files["apps/web/src/main.ts"].FromBuildOutput)
}

func TestParseMergesTheRecordsOfACopiedSourceWithTheDirectOnesAndIsNoLongerFromTheBuildOutput(t *testing.T) {
	data := "SF:bazel-out/k8-fastbuild/bin/apps/web/src/main.ts\nDA:1,1\nDA:2,0\nend_of_record\n" +
		"SF:apps/web/src/main.ts\nDA:2,3\nDA:3,1\nend_of_record\n"

	files := parseData(t, []byte(data))

	require.Len(t, files, 1)
	assert.Equal(t, map[int]int{1: 1, 2: 3, 3: 1}, files["apps/web/src/main.ts"].Lines)
	assert.False(t, files["apps/web/src/main.ts"].FromBuildOutput)
}

func TestParseOfAFileOnlyDirectIsNotFromTheBuildOutput(t *testing.T) {
	files := parseData(t, []byte("SF:core/a.go\nDA:1,1\nend_of_record\n"))

	assert.False(t, files["core/a.go"].FromBuildOutput)
}
