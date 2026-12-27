package sarif_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

func TestParseArchitectureViolations_ValidDocument(t *testing.T) {
	data := []byte(`{
		"runs": [{
			"results": [
				{
					"ruleId": "layer_violation",
					"message": {"text": "forbidden dependency"},
					"properties": {"sourcePkg": "com.api", "targetPkg": "com.domain"}
				},
				{
					"ruleId": "dependency_rule",
					"message": {"text": "not allowed"},
					"properties": {"sourcePkg": "com.infra", "targetPkg": "com.app"}
				}
			]
		}]
	}`)

	violations, err := sarif.ParseArchitectureViolations(data)

	require.NoError(t, err)
	require.Len(t, violations, 2)
	assert.Equal(t, "layer_violation", violations[0].Rule)
	assert.Equal(t, "com.api", violations[0].SourcePkg)
	assert.Equal(t, "com.domain", violations[0].TargetPkg)
	assert.Equal(t, "forbidden dependency", violations[0].Message)
	assert.Equal(t, "dependency_rule", violations[1].Rule)
}

func TestParseArchitectureViolations_EmptyResults(t *testing.T) {
	data := []byte(`{"runs": [{"results": []}]}`)

	violations, err := sarif.ParseArchitectureViolations(data)

	require.NoError(t, err)
	assert.Empty(t, violations)
}

func TestParseArchitectureViolations_InvalidJSON(t *testing.T) {
	_, err := sarif.ParseArchitectureViolations([]byte(`not json`))

	assert.Error(t, err)
}

func TestParseArchitectureViolations_MultipleRuns(t *testing.T) {
	data := []byte(`{
		"runs": [
			{"results": [{"ruleId": "r1", "message": {"text": "m1"}, "properties": {"sourcePkg": "a", "targetPkg": "b"}}]},
			{"results": [{"ruleId": "r2", "message": {"text": "m2"}, "properties": {"sourcePkg": "c", "targetPkg": "d"}}]}
		]
	}`)

	violations, err := sarif.ParseArchitectureViolations(data)

	require.NoError(t, err)
	assert.Len(t, violations, 2)
}

func TestParseArchitectureViolations_ReadsTheLayersOfThePackages(t *testing.T) {
	data := []byte(`{
		"runs": [{
			"results": [
				{
					"ruleId": "layer_violation",
					"message": {"text": "forbidden dependency"},
					"properties": {"sourcePkg": "core/domain/order", "targetPkg": "core/infra/db", "sourceLayer": "domain", "targetLayer": "infrastructure"}
				},
				{
					"ruleId": "layer_violation",
					"message": {"text": "from an older tool"},
					"properties": {"sourcePkg": "domain", "targetPkg": "infrastructure"}
				}
			]
		}]
	}`)

	violations, err := sarif.ParseArchitectureViolations(data)

	require.NoError(t, err)
	require.Len(t, violations, 2)
	assert.Equal(t, "domain", violations[0].SourceLayer)
	assert.Equal(t, "infrastructure", violations[0].TargetLayer)
	assert.Empty(t, violations[1].SourceLayer)
	assert.Empty(t, violations[1].TargetLayer)
}

func TestParseLayerDependencies_ReadsWhatTheReportSays(t *testing.T) {
	data := []byte(`{"runs": [{"results": [], "properties": {"layerDependencies": [
		{"sourceLayer": "ui", "targetLayer": "domain", "sourcePkg": "internal/ui/a", "targetPkg": "internal/domain/b", "file": "internal/ui/a/a.go", "line": 7},
		{"sourceLayer": "domain", "targetLayer": "ui", "sourcePkg": "internal/domain/b", "targetPkg": "internal/ui/a", "file": "internal/domain/b/b.go", "line": 3}
	]}}]}`)

	dependencies, reported, err := sarif.ParseLayerDependencies(data)

	require.NoError(t, err)
	assert.True(t, reported)
	require.Len(t, dependencies, 2)
	assert.Equal(t, evidencedto.LayerDependency{SourceLayer: "ui", TargetLayer: "domain", SourcePkg: "internal/ui/a", TargetPkg: "internal/domain/b", File: "internal/ui/a/a.go", Line: 7}, dependencies[0])
}

func TestParseLayerDependencies_AnEmptyListIsALookAtThatFoundNothing(t *testing.T) {
	dependencies, reported, err := sarif.ParseLayerDependencies([]byte(`{"runs": [{"results": [], "properties": {"layerDependencies": []}}]}`))

	require.NoError(t, err)
	assert.True(t, reported)
	assert.Empty(t, dependencies)
}

func TestParseLayerDependencies_AReportWithoutThePropertyDoesNotSayIt(t *testing.T) {
	cases := map[string]string{
		"no properties":       `{"runs": [{"results": []}]}`,
		"other properties":    `{"runs": [{"results": [], "properties": {"other": 1}}]}`,
		"a null list":         `{"runs": [{"results": [], "properties": {"layerDependencies": null}}]}`,
		"no runs":             `{"runs": []}`,
		"one run of two says": `{"runs": [{"results": [], "properties": {"layerDependencies": []}}, {"results": []}]}`,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			_, reported, err := sarif.ParseLayerDependencies([]byte(data))

			require.NoError(t, err)
			assert.False(t, reported)
		})
	}
}

func TestParseLayerDependencies_InvalidJSON(t *testing.T) {
	_, _, err := sarif.ParseLayerDependencies([]byte(`not json`))

	assert.Error(t, err)
}
