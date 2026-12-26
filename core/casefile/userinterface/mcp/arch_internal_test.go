package mcp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunArch_AProjectWhoseArchitectureWasNotEvaluatedIsNeverReportedClean(t *testing.T) {
	archJSON := `{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[{"subtype":"architecture","passed":true,"state":"not_evaluated","detail":""}]}]}`

	result, err := runArch(context.Background(), fakeCLI(t, archJSON), ArchInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No architecture violations found")
	assert.Contains(t, result, "core")
	assert.Contains(t, result, "architecture was not evaluated")
}

func TestRunArch_AProjectWithNoArchitectureRulingWasNotEvaluated(t *testing.T) {
	archJSON := `{"projects":[{"name":"web","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[{"subtype":"findings","passed":true,"state":"passed","detail":""}]}]}`

	result, err := runArch(context.Background(), fakeCLI(t, archJSON), ArchInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No architecture violations found")
	assert.Contains(t, result, "web")
	assert.Contains(t, result, "architecture was not evaluated")
}

func TestRunArch_ARulingThatFailedWithoutViolationsSaysWhy(t *testing.T) {
	archJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":0,"rulings":[{"subtype":"architecture","passed":false,"state":"failed","detail":"no architecture evidence was submitted"}]}]}`

	result, err := runArch(context.Background(), fakeCLI(t, archJSON), ArchInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No architecture violations found")
	assert.Contains(t, result, "architecture was not evaluated")
	assert.Contains(t, result, "no architecture evidence was submitted")
}

func TestRunArch_TheProjectsThatWereEvaluatedAreNotHiddenByTheOnesThatWereNot(t *testing.T) {
	archJSON := `{"projects":[` +
		`{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[{"subtype":"architecture","passed":true,"state":"passed","detail":"0 violations"}]},` +
		`{"name":"web","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[]}]}`

	result, err := runArch(context.Background(), fakeCLI(t, archJSON), ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "web")
	assert.Contains(t, result, "architecture was not evaluated")
	assert.NotContains(t, result, "core — architecture was not evaluated")
	assert.Contains(t, result, "No architecture violation was reported by core")
}
