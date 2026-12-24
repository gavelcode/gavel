package parsecoverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/parsecoverage"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		format  string
		source  string
		wantErr bool
	}{
		{
			name:   "valid command",
			data:   []byte("TN:\n"),
			format: "lcov",
			source: "go-test",
		},
		{
			name:    "empty data rejected",
			data:    nil,
			format:  "lcov",
			source:  "go-test",
			wantErr: true,
		},
		{
			name:    "empty format rejected",
			data:    []byte("TN:\n"),
			format:  "",
			source:  "go-test",
			wantErr: true,
		},
		{
			name:    "blank format rejected",
			data:    []byte("TN:\n"),
			format:  "  ",
			source:  "go-test",
			wantErr: true,
		},
		{
			name:    "empty source rejected",
			data:    []byte("TN:\n"),
			format:  "lcov",
			source:  "",
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := parsecoverage.NewQuery(testCase.data, testCase.format, testCase.source)

			if testCase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, parsecoverage.ErrInvalidQuery)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, testCase.data, query.Data())
			assert.Equal(t, testCase.format, query.Format())
			assert.Equal(t, testCase.source, query.Source())
		})
	}
}

func TestNewQueryDefensiveCopyData(t *testing.T) {
	input := []byte("TN:\n")
	query, err := parsecoverage.NewQuery(input, "lcov", "go-test")
	require.NoError(t, err)

	input[0] = 'X'

	assert.Equal(t, []byte("TN:\n"), query.Data(),
		"command copies input data; mutating input does not change command")

	got := query.Data()
	got[0] = 'Y'
	assert.Equal(t, []byte("TN:\n"), query.Data(),
		"command copies data on each get; mutating returned slice does not change command")
}

func TestQueryWithoutSourcesHasNoWorkspaceNorLanguages(t *testing.T) {
	query, err := parsecoverage.NewQuery([]byte("TN:\n"), "lcov", "bazel")
	require.NoError(t, err)

	assert.Empty(t, query.Workspace())
	assert.Empty(t, query.DeclaredLanguages())
}

func TestQueryKeepsTheWorkspaceAndACopyOfTheDeclaredLanguages(t *testing.T) {
	languages := []string{"go", "java"}
	query, err := parsecoverage.NewQuery([]byte("TN:\n"), "lcov", "bazel", parsecoverage.WithSources("/ws", languages))
	require.NoError(t, err)

	languages[0] = "changed"

	assert.Equal(t, "/ws", query.Workspace())
	assert.Equal(t, []string{"go", "java"}, query.DeclaredLanguages())
}
