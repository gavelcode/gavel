package lcov_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
)

func TestLinesRead_ConcatenatedEquivalentToBazelMerge(t *testing.T) {
	merged := "SF:pkg/a.go\nDA:1,4\nDA:2,0\nDA:3,1\nend_of_record\n"
	concatenated := "SF:pkg/a.go\nDA:1,2\nDA:2,0\nDA:3,0\nend_of_record\n" +
		"SF:pkg/a.go\nDA:1,2\nDA:2,0\nDA:3,1\nend_of_record\n"

	fromMerged, err := linesRead([]byte(merged))
	require.NoError(t, err)
	fromConcatenated, err := linesRead([]byte(concatenated))
	require.NoError(t, err)

	assert.Equal(t, coveredAndTotal(fromMerged), coveredAndTotal(fromConcatenated))
}

func coveredAndTotal(perLine map[string]map[int]int) [2]int {
	var covered, total int
	for _, lines := range perLine {
		for _, hits := range lines {
			total++
			if hits > 0 {
				covered++
			}
		}
	}
	return [2]int{covered, total}
}

func TestLinesReadSingleFile(t *testing.T) {
	result, err := linesRead(readFixture(t, "single_lang.lcov"))

	require.NoError(t, err)
	require.Contains(t, result, "src/foo.go")

	foo := result["src/foo.go"]
	assert.Equal(t, 1, foo[1])
	assert.Equal(t, 0, foo[2])
	assert.Equal(t, 1, foo[3])
	assert.Len(t, foo, 3)

	bar := result["src/bar.go"]
	assert.Equal(t, 1, bar[1])
	assert.Len(t, bar, 1)
}

func TestLinesReadEmptyData(t *testing.T) {
	result, err := linesRead(nil)

	require.NoError(t, err)
	assert.Empty(t, result)
}

func TestLinesReadNoDARecords(t *testing.T) {
	data := []byte("SF:src/main.go\nLF:10\nLH:5\nend_of_record\n")

	result, err := linesRead(data)

	require.NoError(t, err)
	assert.Empty(t, result)
}

func TestLinesReadMalformedDARecord(t *testing.T) {
	data := []byte("SF:src/main.go\nDA:abc,1\nend_of_record\n")

	_, err := linesRead(data)

	require.Error(t, err)
	assert.ErrorIs(t, err, lcov.ErrInvalidLine)
}

func TestLinesReadMalformedDAMissingCount(t *testing.T) {
	data := []byte("SF:src/main.go\nDA:10\nend_of_record\n")

	_, err := linesRead(data)

	require.Error(t, err)
	assert.ErrorIs(t, err, lcov.ErrInvalidLine)
}

func TestLinesReadDABeforeSFIsSkipped(t *testing.T) {
	data := []byte("DA:1,5\nSF:src/main.go\nDA:2,3\nend_of_record\n")

	result, err := linesRead(data)

	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Contains(t, result, "src/main.go")
	assert.Len(t, result["src/main.go"], 1)
}

func TestLinesReadMalformedDAHitCount(t *testing.T) {
	data := []byte("SF:src/main.go\nDA:1,abc\nend_of_record\n")

	_, err := linesRead(data)

	require.Error(t, err)
	assert.ErrorIs(t, err, lcov.ErrInvalidLine)
}

func TestLinesReadScannerError(t *testing.T) {
	longLine := make([]byte, 70000)
	for i := range longLine {
		longLine[i] = 'x'
	}
	data := append([]byte("SF:src/foo.go\n"), longLine...)

	_, err := linesRead(data)

	require.Error(t, err)
	assert.ErrorIs(t, err, lcov.ErrScanLCOV)
}

func TestLinesReadDAWithChecksumIsIgnored(t *testing.T) {
	data := []byte("SF:src/handler.py\nDA:1,1,xQtPgCiP5GbtaSZPWs1qaw\nDA:2,0,abc123\nend_of_record\n")

	result, err := linesRead(data)

	require.NoError(t, err)
	require.Contains(t, result, "src/handler.py")
	assert.Equal(t, 1, result["src/handler.py"][1])
	assert.Equal(t, 0, result["src/handler.py"][2])
}

func TestLinesReadMultipleFiles(t *testing.T) {
	data := []byte("SF:a.go\nDA:1,5\nend_of_record\nSF:b.go\nDA:2,0\nend_of_record\n")

	result, err := linesRead(data)

	require.NoError(t, err)
	assert.Len(t, result, 2)
	assert.Equal(t, 5, result["a.go"][1])
	assert.Equal(t, 0, result["b.go"][2])
}

func TestLinesReadDuplicateFileMergesWithMax(t *testing.T) {
	data := []byte(
		"SF:shared.go\nDA:1,10\nDA:2,5\nDA:3,0\nLF:3\nLH:2\nend_of_record\n" +
			"SF:shared.go\nDA:1,0\nDA:2,8\nDA:3,0\nLF:3\nLH:1\nend_of_record\n",
	)

	result, err := linesRead(data)

	require.NoError(t, err)
	require.Contains(t, result, "shared.go")
	shared := result["shared.go"]
	assert.Equal(t, 10, shared[1])
	assert.Equal(t, 8, shared[2])
	assert.Equal(t, 0, shared[3])
}

func TestLinesRead_NamesAFileByItsPathInTheWorkspaceWhereverTheBuildRan(t *testing.T) {
	result, err := linesRead([]byte("SF:/home/ci/.cache/bazel/abc/execroot/_main/core/a.go\nDA:1,1\nend_of_record\n"))

	require.NoError(t, err)
	assert.Equal(t, map[string]map[int]int{"core/a.go": {1: 1}}, result)
}

func TestLinesRead_ACopyInTheBuildOutputIsNamedByItsPathInTheWorkspace(t *testing.T) {
	result, err := linesRead([]byte("SF:/home/ci/.cache/bazel/abc/execroot/_main/bazel-out/k8-fastbuild/bin/apps/web/src/main.ts\nDA:4,2\nend_of_record\n"))

	require.NoError(t, err)
	assert.Equal(t, map[string]map[int]int{"apps/web/src/main.ts": {4: 2}}, result)
}

func linesRead(data []byte) (map[string]map[int]int, error) {
	parsed, err := lcov.NewParser().Parse(context.Background(), data)
	if err != nil {
		return nil, fmt.Errorf("read the lines: %w", err)
	}
	read := make(map[string]map[int]int)
	for _, file := range parsed.Files {
		if len(file.Lines) > 0 {
			read[file.Path] = file.Lines
		}
	}
	return read, nil
}
