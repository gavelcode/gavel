package parsecoverage

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubParser struct {
	result Parsed
	err    error
}

func (s *stubParser) Parse(_ context.Context, _ []byte) (Parsed, error) {
	return s.result, s.err
}

type stubSourceCode struct{}

func (stubSourceCode) HoldsFile(string, string) bool { return false }

func (stubSourceCode) DeclaresItselfGenerated(string, string) (bool, error) { return false, nil }
func (stubSourceCode) ExecutableLinesOf(string, string) ([]int, error)      { return nil, nil }
func (stubSourceCode) TestLinesOf(string, string) ([]int, error)            { return nil, nil }

func TestExecuteNewEvidenceError(t *testing.T) {
	handler := &Handler{
		parsers: map[string]Parser{
			"lcov": &stubParser{result: Parsed{Files: []File{{Path: "a.go", TotalLines: 100, CoveredLines: 80}}}},
		},
		code: stubSourceCode{},
		now:  func() time.Time { return time.Time{} },
	}

	query := Query{data: []byte("data"), format: "lcov", source: "bazel"}

	_, err := handler.Execute(context.Background(), query)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "build evidence")
}
