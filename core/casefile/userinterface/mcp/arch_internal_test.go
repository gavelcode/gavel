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

func TestRunArch_ARulingThatFailedWithoutViolationsIsNotCalledNotEvaluated(t *testing.T) {
	archJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":0,"rulings":[{"subtype":"architecture","passed":false,"state":"failed","detail":"no architecture evidence was submitted"}]}]}`

	result, err := runArch(context.Background(), fakeCLI(t, archJSON), ArchInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No architecture violations found")
	assert.NotContains(t, result, "not evaluated", "the rule was evaluated, and it failed")
	assert.Contains(t, result, "core — architecture rule failed: no architecture evidence was submitted")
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

func TestRunArch_ACircleBetweenLayersIsNotAnArrowToNowhere(t *testing.T) {
	archJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":1,"newness":{"new_violations":1},"rulings":[{"subtype":"architecture","passed":false,"detail":"1 violation"}],"violations":[{"rule":"detect_cycles","source_pkg":"application,platform","target_pkg":"","message":"layers application, platform depend on one another in a circle: application -> platform (a.go:3 imports b), platform -> application (b.go:4 imports a)","status":"new"}]}]}`

	result, err := runArch(context.Background(), fakeCLI(t, archJSON), ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "detect_cycles: application,platform\n")
	assert.NotContains(t, result, "→ \n")
}

const archWithAccepted = `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":2,` +
	`"newness":{"violations_compared":true,"violations_comparison":"compared","new_violations":1,"accepted_violations":1},` +
	`"rulings":[{"subtype":"architecture","passed":false,"detail":"1 new violation"}],` +
	`"violations":[` +
	`{"id":"layer:api:domain","rule":"layer","source_pkg":"api","target_pkg":"domain","message":"api/new.go imports domain","status":"new"},` +
	`{"id":"layer:app:infra","rule":"layer","source_pkg":"app","target_pkg":"infra","message":"app/old.go imports infra","status":"existing"}]}]}`

func TestRunArch_TheAcceptedViolationsAreCountedAndListedOnlyWhenAskedFor(t *testing.T) {
	asked, err := runArch(context.Background(), fakeCLI(t, archWithAccepted), ArchInput{IncludeAccepted: true})
	require.NoError(t, err)
	assert.Contains(t, asked, "api/new.go imports domain")
	assert.Contains(t, asked, "app/old.go imports infra")
	assert.Contains(t, asked, "[already accepted]")

	plain, err := runArch(context.Background(), fakeCLI(t, archWithAccepted), ArchInput{})
	require.NoError(t, err)
	assert.Contains(t, plain, "api/new.go imports domain")
	assert.NotContains(t, plain, "app/old.go imports infra")
	assert.Contains(t, plain, "include_accepted: true lists them")
}

func TestRunArch_WhenOnlyAcceptedViolationsRemainTheyAreListedOnRequest(t *testing.T) {
	archJSON := `{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":1,` +
		`"newness":{"violations_compared":true,"violations_comparison":"compared","new_violations":0,"accepted_violations":1},` +
		`"rulings":[{"subtype":"architecture","passed":true,"detail":"0 new"}],` +
		`"violations":[{"id":"layer:app:infra","rule":"layer","source_pkg":"app","target_pkg":"infra","message":"app/old.go imports infra","status":"existing"}]}]}`

	asked, err := runArch(context.Background(), fakeCLI(t, archJSON), ArchInput{IncludeAccepted: true})
	require.NoError(t, err)
	assert.Contains(t, asked, "No new architecture violations (1 already accepted)")
	assert.Contains(t, asked, "app/old.go imports infra")

	plain, err := runArch(context.Background(), fakeCLI(t, archJSON), ArchInput{})
	require.NoError(t, err)
	assert.NotContains(t, plain, "app/old.go imports infra")
}
