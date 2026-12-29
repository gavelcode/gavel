package json_test

import (
	"bytes"
	encjson "encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
)

func TestWriteNoTargetBuilds_AnswersWithoutProjects(t *testing.T) {
	var buf bytes.Buffer

	require.NoError(t, json.WriteNoTargetBuilds(&buf, "main.go", "no Bazel target builds main.go"))

	assert.JSONEq(t, `{"projects":[],"no_target_builds":{"file":"main.go","message":"no Bazel target builds main.go"}}`, buf.String())
}

func TestWrite_EmptyResults(t *testing.T) {
	var buf bytes.Buffer

	err := json.Write(&buf, nil, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	projects, ok := got["projects"].([]any)
	require.True(t, ok)
	assert.Empty(t, projects)
}

func TestWrite_WithResults(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "backend", Verdict: "pass", FindingsCount: 0, CoveragePercent: 85.5},
		{Name: "frontend", Verdict: "fail", FindingsCount: 3, CoveragePercent: 40.0},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	assert.Len(t, projects, 2)

	first := projects[0].(map[string]any)
	assert.Equal(t, "backend", first["name"])
	assert.Equal(t, "pass", first["verdict"])
	assert.Equal(t, float64(0), first["findings_count"])
	assert.Equal(t, 85.5, first["coverage_percent"])
}

func TestWrite_IncludesCoverageByFile(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "fail",
			CoveragePercent: 50.0,
			CoverageByFile: []evidencedto.FileCoverage{
				{FilePath: "main.go", Covered: []int{1, 2}, Uncovered: []int{3, 4}},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	first := got["projects"].([]any)[0].(map[string]any)
	files := first["coverage_by_file"].([]any)
	require.Len(t, files, 1)
	file := files[0].(map[string]any)
	assert.Equal(t, "main.go", file["file_path"])
	assert.Equal(t, float64(2), file["covered_lines"])
	assert.Equal(t, float64(4), file["total_lines"])
	assert.Equal(t, 50.0, file["percent"])
	assert.Equal(t, []any{float64(1), float64(2)}, file["covered"])
	assert.Equal(t, []any{float64(3), float64(4)}, file["uncovered"])
}

var fiveMore = 5.0

func TestWrite_ACoverageThatWasNotComparedHasNoCoverageDelta(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "backend", Verdict: "pass", CoveragePercent: 40.5, Delta: judgeworkspace.Delta{HasPrevious: true}}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	delta := got["projects"].([]any)[0].(map[string]any)["delta"].(map[string]any)
	assert.NotContains(t, delta, "coverage_delta")
}

func TestWrite_WithoutCoverageByFileInTheBaselineNoFileIsNewNorCompared(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{{
		Name:            "backend",
		Verdict:         "pass",
		CoveragePercent: 50,
		CoverageByFile:  []evidencedto.FileCoverage{{FilePath: "main.go", Covered: []int{1}, Uncovered: []int{2}}},
		Delta:           judgeworkspace.Delta{HasPrevious: true},
	}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	file := got["projects"].([]any)[0].(map[string]any)["coverage_by_file"].([]any)[0].(map[string]any)
	assert.NotContains(t, file, "is_new")
	assert.NotContains(t, file, "previous_percent")
	assert.NotContains(t, file, "coverage_delta")
}

func TestWrite_IncludesPerFileCoverageDiff(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "pass",
			CoveragePercent: 100.0,
			CoverageByFile: []evidencedto.FileCoverage{
				{FilePath: "main.go", Covered: []int{1, 2, 3, 4}, Uncovered: []int{}},
				{FilePath: "new.go", Covered: []int{1}, Uncovered: []int{2}},
			},
			PreviousCoverageByFile: []evidencedto.FileCoverage{
				{FilePath: "main.go", Covered: []int{1, 2}, Uncovered: []int{3, 4}},
			},
			Delta: judgeworkspace.Delta{HasPrevious: true},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	first := got["projects"].([]any)[0].(map[string]any)
	byPath := map[string]map[string]any{}
	for _, f := range first["coverage_by_file"].([]any) {
		m := f.(map[string]any)
		byPath[m["file_path"].(string)] = m
	}

	main := byPath["main.go"]
	assert.Equal(t, 50.0, main["previous_percent"])
	assert.Equal(t, 50.0, main["coverage_delta"])
	_, mainIsNew := main["is_new"]
	assert.False(t, mainIsNew, "unchanged-baseline file is not new")

	newFile := byPath["new.go"]
	assert.Equal(t, true, newFile["is_new"])
	_, hasPrev := newFile["previous_percent"]
	assert.False(t, hasPrev, "new file has no previous_percent")
}

func TestWrite_OmitsPerFileDiffOnFirstRun(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "pass",
			CoveragePercent: 100.0,
			CoverageByFile: []evidencedto.FileCoverage{
				{FilePath: "main.go", Covered: []int{1, 2}, Uncovered: []int{}},
			},
			Delta: judgeworkspace.Delta{HasPrevious: false},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	first := got["projects"].([]any)[0].(map[string]any)
	file := first["coverage_by_file"].([]any)[0].(map[string]any)
	_, hasPrev := file["previous_percent"]
	assert.False(t, hasPrev, "first run: no previous_percent")
	_, isNew := file["is_new"]
	assert.False(t, isNew, "first run: files are not flagged new")
}

func TestWrite_OmitsCoverageByFileWhenSkipped(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "pass",
			CoverageSkipped: true,
			CoverageByFile: []evidencedto.FileCoverage{
				{FilePath: "main.go", Covered: []int{1}, Uncovered: []int{2}},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	first := got["projects"].([]any)[0].(map[string]any)
	_, present := first["coverage_by_file"]
	assert.False(t, present)
}

func TestWrite_IncludesRulings(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "fail",
			FindingsCount:   3,
			CoveragePercent: 65.0,
			Rulings: []finalize.RulingView{
				{Subtype: "code_quality", Passed: false, Detail: "3 exceed threshold"},
				{Subtype: "coverage", Passed: false, Detail: "65.0% < 80.0%"},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	rulings := project["rulings"].([]any)
	assert.Len(t, rulings, 2)

	first := rulings[0].(map[string]any)
	assert.Equal(t, "code_quality", first["subtype"])
	assert.Equal(t, false, first["passed"])
	assert.Equal(t, "3 exceed threshold", first["detail"])
}

func TestWrite_IncludesFindings(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:          "backend",
			Verdict:       "fail",
			FindingsCount: 1,
			Findings: []evidencedto.Finding{
				{Tool: "PMD", RuleID: "NullCheck", Severity: "error", FilePath: "api.go", Line: 42, Message: "null check", FingerprintID: "fp1"},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	findings := project["findings"].([]any)
	assert.Len(t, findings, 1)

	first := findings[0].(map[string]any)
	assert.Equal(t, "PMD", first["tool"])
	assert.Equal(t, "NullCheck", first["rule_id"])
	assert.Equal(t, "error", first["severity"])
	assert.Equal(t, "api.go", first["file_path"])
	assert.Equal(t, float64(42), first["line"])
}

func TestWrite_IncludesViolations(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "fail",
			ViolationsCount: 1,
			Violations: []evidencedto.Violation{
				{Rule: "layer_violation", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	violations := project["violations"].([]any)
	assert.Len(t, violations, 1)

	first := violations[0].(map[string]any)
	assert.Equal(t, "layer_violation", first["rule"])
	assert.Equal(t, "api", first["source_pkg"])
	assert.Equal(t, "domain", first["target_pkg"])
}

func TestWrite_DoesNotSayHowManyWereFixedWhenItIsNotKnown(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{{
		Name: "backend", Verdict: "pass",
		Delta: judgeworkspace.Delta{HasPrevious: true, HasPreviousFindings: true, NewCount: 3, ExistingCount: 4, WhyFixedUnknown: "the run is over part of the project"},
	}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	delta := got["projects"].([]any)[0].(map[string]any)["delta"].(map[string]any)
	assert.NotContains(t, delta, "fixed_count")
	assert.NotContains(t, delta, "fixed_violations_count")
	assert.NotContains(t, delta, "findings_delta", "new minus fixed is not known when what was fixed is not")
	assert.NotContains(t, delta, "violations_delta")
	assert.Equal(t, "the run is over part of the project", delta["fixed_unknown_because"])
	assert.Equal(t, float64(3), delta["new_count"])
}

func TestWrite_IncludesDelta(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:          "backend",
			Verdict:       "fail",
			FindingsCount: 42,
			Findings: []evidencedto.Finding{
				{Tool: "PMD", RuleID: "R1", Severity: "error", FilePath: "a.go", Line: 1, Message: "m", FingerprintID: "fp-new"},
				{Tool: "PMD", RuleID: "R2", Severity: "warning", FilePath: "b.go", Line: 2, Message: "m", FingerprintID: "fp-old"},
			},
			Delta: judgeworkspace.Delta{
				HasPrevious:         true,
				HasPreviousFindings: true,
				NewCount:            3,
				FixedCount:          8,
				ExistingCount:       31,
				FindingsDelta:       -5,
				CoverageDelta:       &fiveMore,
				NewFingerprints:     map[string]bool{"fp-new": true},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)

	delta := project["delta"].(map[string]any)
	assert.Equal(t, true, delta["has_previous"])
	assert.Equal(t, float64(3), delta["new_count"])
	assert.Equal(t, float64(8), delta["fixed_count"])
	assert.Equal(t, float64(31), delta["existing_count"])
	assert.Equal(t, float64(-5), delta["findings_delta"])
	assert.Equal(t, 5.0, delta["coverage_delta"])

	findings := project["findings"].([]any)
	first := findings[0].(map[string]any)
	assert.Equal(t, "new", first["status"])
	second := findings[1].(map[string]any)
	assert.Equal(t, "existing", second["status"])
}

func TestWrite_IncludesCoverageTree(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "pass",
			CoveragePercent: 75.0,
			CoverageByFile: []evidencedto.FileCoverage{
				{FilePath: "pkg/a.go", Covered: []int{1, 2, 3}, Uncovered: []int{4}},
				{FilePath: "pkg/b.go", Covered: []int{1}, Uncovered: []int{2, 3}},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)

	ct, ok := project["coverage_tree"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(4), ct["covered_lines"])
	assert.Equal(t, float64(7), ct["total_lines"])

	children := ct["children"].([]any)
	require.Len(t, children, 1)
	pkg := children[0].(map[string]any)
	assert.Equal(t, "pkg", pkg["path"])
	assert.Equal(t, float64(4), pkg["covered_lines"])
}

func TestWrite_IncludesFindingsTree(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:          "backend",
			Verdict:       "fail",
			FindingsCount: 2,
			Findings: []evidencedto.Finding{
				{Tool: "PMD", RuleID: "R1", Severity: "error", FilePath: "pkg/a.go", Line: 1, Message: "m", FingerprintID: "fp1"},
				{Tool: "PMD", RuleID: "R2", Severity: "warning", FilePath: "pkg/a.go", Line: 2, Message: "m", FingerprintID: "fp2"},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)

	ft, ok := project["findings_tree"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(2), ft["count"])

	bySev := ft["by_severity"].(map[string]any)
	assert.Equal(t, float64(1), bySev["error"])
	assert.Equal(t, float64(1), bySev["warning"])
}

func TestWrite_OmitsTreesWhenCoverageSkipped(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "pass",
			CoverageSkipped: true,
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	_, hasCovTree := project["coverage_tree"]
	assert.False(t, hasCovTree)
}

func TestWrite_IncludesGitMetadata(t *testing.T) {
	var buf bytes.Buffer
	startedAt := time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC)
	results := []judgeworkspace.ProjectResult{
		{
			Name:      "backend",
			Verdict:   "pass",
			CommitSHA: "abc123def456",
			Branch:    "main",
			StartedAt: startedAt,
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	assert.Equal(t, "abc123def456", project["commit_sha"])
	assert.Equal(t, "main", project["branch"])
	assert.Equal(t, "2025-06-20T10:00:00Z", project["started_at"])
}

func TestWrite_NoDeltaOnFirstRun(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "backend", Verdict: "pass", Delta: judgeworkspace.Delta{HasPrevious: false}},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	_, hasDelta := project["delta"]
	assert.False(t, hasDelta)
}

func TestWrite_IncludesViolationStatusWithArchDelta(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:            "backend",
			Verdict:         "fail",
			ViolationsCount: 2,
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "infra", TargetPkg: "ui", Message: "bad"},
			},
			Delta: judgeworkspace.Delta{
				HasArchPrevious: true,
				NewViolationIDs: map[string]bool{"layer:api:domain": true},
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	violations := project["violations"].([]any)
	require.Len(t, violations, 2)
	assert.Equal(t, "new", violations[0].(map[string]any)["status"])
	assert.Equal(t, "existing", violations[1].(map[string]any)["status"])
}

func TestWrite_IncludesBuildWarning(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "backend", Verdict: "pass", BuildWarning: "partial failure"},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	assert.Equal(t, "partial failure", project["build_warning"])
}

func TestWrite_ArchDeltaOnly(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{
			Name:    "backend",
			Verdict: "pass",
			Delta: judgeworkspace.Delta{
				HasArchPrevious:         true,
				NewViolationsCount:      1,
				FixedViolationsCount:    2,
				ExistingViolationsCount: 3,
			},
		},
	}

	err := json.Write(&buf, results, nil)

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	delta := project["delta"].(map[string]any)
	assert.Equal(t, float64(1), delta["new_violations_count"])
	assert.Equal(t, float64(2), delta["fixed_violations_count"])
	assert.Equal(t, float64(3), delta["existing_violations_count"])
}

func TestWrite_MarksFindingProvenance(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{{
		Name: "payments", Verdict: "fail", FindingsCount: 2,
		Findings: []evidencedto.Finding{
			{Tool: "golangci-lint", RuleID: "R1", Severity: "error", FilePath: "a.go", Line: 1, FingerprintID: "fp1", Provenance: "catalog"},
			{Tool: "shellcheck", RuleID: "SC2086", Severity: "warning", FilePath: "a.sh", Line: 2, FingerprintID: "fp2", Provenance: "bridge"},
			{Tool: "legacy", RuleID: "R3", Severity: "note", FilePath: "b.go", Line: 3, FingerprintID: "fp3"},
		},
	}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got struct {
		Projects []struct {
			Findings []struct {
				Tool       string `json:"tool"`
				Provenance string `json:"provenance"`
			} `json:"findings"`
		} `json:"projects"`
	}
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	findings := got.Projects[0].Findings
	assert.Equal(t, "catalog", findings[0].Provenance)
	assert.Equal(t, "bridge", findings[1].Provenance)
	assert.Equal(t, "catalog", findings[2].Provenance, "unmarked findings are catalog")
}

func TestWrite_IncludesToolFailuresWithProvenance(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{{
		Name: "payments", Verdict: "fail",
		ToolFailures: []evidencedto.ToolFailure{
			{Tool: "shellcheck", Reason: "no SARIF files", Provenance: "bridge"},
			{Tool: "ErrorProne", Reason: "partial", Degraded: true},
		},
	}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got struct {
		Projects []struct {
			ToolFailures []struct {
				Tool       string `json:"tool"`
				Reason     string `json:"reason"`
				Degraded   bool   `json:"degraded"`
				Provenance string `json:"provenance"`
			} `json:"tool_failures"`
		} `json:"projects"`
	}
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	failures := got.Projects[0].ToolFailures
	require.Len(t, failures, 2)
	assert.Equal(t, "shellcheck", failures[0].Tool)
	assert.Equal(t, "bridge", failures[0].Provenance)
	assert.Equal(t, "catalog", failures[1].Provenance)
	assert.True(t, failures[1].Degraded)
}

func TestWrite_CarriesTheCoverageWarningAndNoCoveragePercentWhenNotMeasured(t *testing.T) {
	var buf bytes.Buffer
	err := json.Write(&buf, []judgeworkspace.ProjectResult{
		{Name: "web", Verdict: "fail", NoCoverageData: true, CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageIncompleteTestsFailed}}},
	}, nil)
	require.NoError(t, err)

	var decoded map[string][]map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &decoded))
	project := decoded["projects"][0]
	assert.Equal(t, "Coverage was not measured: coverage is incomplete — some tests failed.", project["coverage_warning"])
	assert.NotContains(t, project, "coverage_percent")
	assert.NotContains(t, project, "coverage_tree")
}

func TestWrite_ListsTheTestsRulingLikeAnyOther(t *testing.T) {
	var buf bytes.Buffer
	err := json.Write(&buf, []judgeworkspace.ProjectResult{{
		Name: "web", Verdict: "fail",
		Rulings: []finalize.RulingView{{Subtype: "tests", Passed: false, Detail: "tests failed"}},
	}}, nil)
	require.NoError(t, err)

	var decoded map[string][]struct {
		Rulings []map[string]any `json:"rulings"`
	}
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &decoded))
	ruling := decoded["projects"][0].Rulings[0]
	assert.Equal(t, "tests", ruling["subtype"])
	assert.Equal(t, false, ruling["passed"])
	assert.Equal(t, "tests failed", ruling["detail"])
}

func TestWrite_SaysWhetherEachRulingWasEvaluated(t *testing.T) {
	var buf bytes.Buffer
	err := json.Write(&buf, []judgeworkspace.ProjectResult{{
		Name: "web", Verdict: "pass",
		Rulings: []finalize.RulingView{
			{Subtype: "code_quality", Passed: true},
			{Subtype: "coverage", Passed: true, State: "not_evaluated"},
		},
	}}, nil)
	require.NoError(t, err)

	var decoded map[string][]struct {
		Rulings []map[string]any `json:"rulings"`
	}
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &decoded))
	rulings := decoded["projects"][0].Rulings
	assert.Equal(t, true, rulings[0]["evaluated"])
	assert.Equal(t, false, rulings[1]["evaluated"])
	assert.Equal(t, true, rulings[1]["passed"])
	assert.Equal(t, "not_evaluated", rulings[1]["state"])
}

func TestWrite_SaysWhoJudgedEachProject(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "backend", Verdict: "fail", JudgedBy: judgeworkspace.JudgedByServer},
		{Name: "frontend", Verdict: "pass", JudgedBy: judgeworkspace.JudgedByLocal},
		{Name: "tools", Verdict: "pass"},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	assert.Equal(t, "server", projects[0].(map[string]any)["judged_by"])
	assert.Equal(t, "local", projects[1].(map[string]any)["judged_by"])
	assert.Equal(t, "local", projects[2].(map[string]any)["judged_by"])
}

func TestWrite_SaysWhereTheGateCameFromAndTheServerWhenThereIsOne(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "backend", Verdict: "pass", GateFrom: "server", ServerURL: "https://gavel.example"},
		{Name: "frontend", Verdict: "pass", GateFrom: "gavel.yaml"},
		{Name: "tools", Verdict: "pass"},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	assert.Equal(t, "server", projects[0].(map[string]any)["gate_from"])
	assert.Equal(t, "https://gavel.example", projects[0].(map[string]any)["server_url"])
	assert.Equal(t, "gavel.yaml", projects[1].(map[string]any)["gate_from"])
	assert.NotContains(t, projects[1].(map[string]any), "server_url")
	assert.Equal(t, "gavel.yaml", projects[2].(map[string]any)["gate_from"], "a result from before the field existed was judged with gavel.yaml")
}

func TestWrite_SaysHowManyFindingsAndViolationsAreNewAndHowManyAreAccepted(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{{
		Name: "core",
		Newness: judgeworkspace.Newness{
			Findings: judgeworkspace.Compared, NewFindings: 2, AcceptedFindings: 9,
			Violations: judgeworkspace.Compared, NewViolations: 1, AcceptedViolations: 3,
		},
	}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	newness := got["projects"].([]any)[0].(map[string]any)["newness"].(map[string]any)
	assert.Equal(t, map[string]any{
		"findings_compared": true, "findings_comparison": "compared", "new_findings": float64(2), "accepted_findings": float64(9),
		"violations_compared": true, "violations_comparison": "compared", "new_violations": float64(1), "accepted_violations": float64(3),
	}, newness)
}

func TestWrite_SaysWhyNothingWasComparedAndCountsNoNewFinding(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "absolute", Newness: judgeworkspace.Newness{Findings: judgeworkspace.AbsoluteRun, Violations: judgeworkspace.AbsoluteRun}},
		{Name: "first", Newness: judgeworkspace.Newness{Findings: judgeworkspace.NoBaseline, NewFindings: 4, Violations: judgeworkspace.NoBaseline}},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	absolute := got["projects"].([]any)[0].(map[string]any)["newness"].(map[string]any)
	first := got["projects"].([]any)[1].(map[string]any)["newness"].(map[string]any)
	assert.Equal(t, "absolute", absolute["findings_comparison"])
	assert.Equal(t, "absolute", absolute["violations_comparison"])
	assert.Equal(t, false, absolute["findings_compared"])
	assert.Equal(t, float64(0), absolute["new_findings"])
	assert.Equal(t, "no_baseline", first["findings_comparison"])
	assert.Equal(t, float64(4), first["new_findings"])
}

func TestWrite_EachViolationCarriesItsIdentity(t *testing.T) {
	var buf bytes.Buffer
	first := evidencedto.Violation{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "api/a.go imports domain"}
	second := evidencedto.Violation{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "api/b.go imports domain"}
	results := []judgeworkspace.ProjectResult{{Name: "core", Violations: []evidencedto.Violation{first, second}}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	violations := got["projects"].([]any)[0].(map[string]any)["violations"].([]any)
	require.Len(t, violations, 2)
	assert.Equal(t, first.ID(), violations[0].(map[string]any)["id"])
	assert.Equal(t, violations[0].(map[string]any)["id"], violations[1].(map[string]any)["id"])
	assert.NotEmpty(t, first.ID())
}

func TestWrite_CoverageThatWasNotMeasuredIsOmittedNotWrittenAsZero(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", NoCoverageData: true, CoveragePercent: 0}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	assert.NotContains(t, project, "coverage_percent")
	assert.NotContains(t, project, "coverage_by_file")
	assert.NotContains(t, project, "coverage_tree")
}

func TestWrite_NewCodeCoverageIsWrittenOnlyWhenSomethingWasMeasured(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "unmeasured"},
		{Name: "measured", NewCodeMeasured: true, NewCodeCoveragePercent: 50},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	assert.NotContains(t, projects[0], "new_code_coverage_percent")
	assert.Equal(t, 50.0, projects[1].(map[string]any)["new_code_coverage_percent"])
}

func TestWrite_ThePercentageOfAFileIsTheOneTheApplicationComputesAndTheTreeRepeatsIt(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{{
		Name:            "core",
		CoveragePercent: 66.6,
		CoverageByFile:  []evidencedto.FileCoverage{{FilePath: "pkg/a.go", Covered: []int{1, 2}, Uncovered: []int{3}}},
	}}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	project := got["projects"].([]any)[0].(map[string]any)
	byFile := project["coverage_by_file"].([]any)[0].(map[string]any)["percent"].(float64)
	assert.InDelta(t, 66.666666666, byFile, 1e-6)
	root := project["coverage_tree"].(map[string]any)
	assert.Equal(t, byFile, root["percent"])
	assert.Equal(t, byFile, root["children"].([]any)[0].(map[string]any)["files"].([]any)[0].(map[string]any)["percent"])
}

func TestWrite_SaysWhetherTheCoverageIsIncomplete(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "complete"},
		{Name: "partial", CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageRunPartial}}},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	assert.Equal(t, false, projects[0].(map[string]any)["coverage_incomplete"])
	assert.Equal(t, true, projects[1].(map[string]any)["coverage_incomplete"])
}

func TestWrite_SaysWhichToolsReportedAndAlwaysWritesTheList(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "looked", ReportedTools: []string{"golangci-lint"}},
		{Name: "nobody"},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	assert.Equal(t, []any{"golangci-lint"}, projects[0].(map[string]any)["reported_tools"])
	assert.Equal(t, []any{}, projects[1].(map[string]any)["reported_tools"])
	assert.Equal(t, false, projects[0].(map[string]any)["nobody_looked"])
	assert.Equal(t, true, projects[1].(map[string]any)["nobody_looked"])
}

func TestWrite_PrintsTheNotesOfEachProjectWithTheirCodeAndTheirSentence(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "quiet", ReportedTools: []string{"revive"}, Newness: judgeworkspace.Newness{Findings: judgeworkspace.Compared}},
		{Name: "loud", Newness: judgeworkspace.Newness{Findings: judgeworkspace.NoBaseline}, BuildWarning: "bazel build had failures", ReportedTools: []string{"revive"}},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got map[string][]map[string]any
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, []any{}, got["projects"][0]["notes"], "the key is always there")
	assert.Equal(t, []any{
		map[string]any{"code": "build_failed", "text": "The bazel build had failures, so results may be incomplete and the verdict is unreliable: bazel build had failures."},
		map[string]any{"code": "no_baseline", "text": "No baseline to compare with: every finding counts as new."},
	}, got["projects"][1]["notes"])
}

func TestWrite_ARulingSaysWhetherItFailedForWhatIsNew(t *testing.T) {
	var buf bytes.Buffer
	result := judgeworkspace.ProjectResult{Name: "core", Rulings: []finalize.RulingView{
		{Subtype: "license", State: "failed"},
		{Subtype: "architecture", State: "failed", FailedForWhatIsNew: true},
	}}

	require.NoError(t, json.Write(&buf, []judgeworkspace.ProjectResult{result}, nil))

	var decoded struct {
		Projects []struct {
			Rulings []struct {
				FailedForWhatIsNew bool `json:"failed_for_what_is_new"`
			} `json:"rulings"`
		} `json:"projects"`
	}
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &decoded))
	assert.False(t, decoded.Projects[0].Rulings[0].FailedForWhatIsNew)
	assert.True(t, decoded.Projects[0].Rulings[1].FailedForWhatIsNew)
}

func TestWrite_TheDeltaSaysWhetherTheBaselineHasCoverageByFile(t *testing.T) {
	with := judgeworkspace.ProjectResult{Name: "with", Delta: judgeworkspace.Delta{HasPrevious: true}, BaselineHasCoverageByFile: true}
	without := judgeworkspace.ProjectResult{Name: "without", Delta: judgeworkspace.Delta{HasPrevious: true}}

	var buf bytes.Buffer
	require.NoError(t, json.Write(&buf, []judgeworkspace.ProjectResult{with, without}, nil))

	var got struct {
		Projects []struct {
			Delta struct {
				BaselineHasCoverageByFile bool `json:"baseline_has_coverage_by_file"`
			} `json:"delta"`
		} `json:"projects"`
	}
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	assert.True(t, got.Projects[0].Delta.BaselineHasCoverageByFile)
	assert.False(t, got.Projects[1].Delta.BaselineHasCoverageByFile)
}

func TestWrite_SaysWhetherTheAnalysisIsIncomplete(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "failed", ToolFailures: []evidencedto.ToolFailure{{Tool: "semgrep", Reason: "crashed"}}},
		{Name: "complete"},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got struct {
		Projects []struct {
			AnalysisIncomplete bool `json:"analysis_incomplete"`
		} `json:"projects"`
	}
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	assert.True(t, got.Projects[0].AnalysisIncomplete)
	assert.False(t, got.Projects[1].AnalysisIncomplete)
}

func TestWrite_AProjectThatWasNotJudgedSaysSoAndHasNoFigures(t *testing.T) {
	var buf bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "a", Verdict: "pass", FindingsCount: 2, JudgedBy: judgeworkspace.JudgedByLocal, CoveragePercent: 50},
		{Name: "b", Verdict: "fail", NotJudged: "no target matches //b/...", CommitSHA: "abc", GateFrom: "gavel.yaml", JudgedBy: judgeworkspace.JudgedByLocal},
	}

	require.NoError(t, json.Write(&buf, results, nil))

	var got struct {
		Projects []map[string]any `json:"projects"`
	}
	require.NoError(t, encjson.Unmarshal(buf.Bytes(), &got))
	judged, unjudged := got.Projects[0], got.Projects[1]
	assert.NotContains(t, judged, "not_judged")
	assert.Contains(t, judged, "judged_by")
	assert.Contains(t, judged, "findings_count")
	assert.Contains(t, judged, "newness")
	assert.Equal(t, "no target matches //b/...", unjudged["not_judged"])
	for _, absent := range []string{"judged_by", "gate_from", "findings_count", "violations_count", "coverage_percent", "newness", "delta"} {
		assert.NotContains(t, unjudged, absent)
	}
}

func TestWrite_AProjectThatWasSkippedIsListedWithItsReason(t *testing.T) {
	var buf bytes.Buffer

	require.NoError(t, json.Write(&buf, nil, []judgeworkspace.SkippedProject{{Name: "free", Reason: "it has no analyzer"}}))

	assert.JSONEq(t, `{"projects":[],"skipped":[{"name":"free","reason":"it has no analyzer"}]}`, buf.String())
}

func TestWrite_WithoutSkippedProjectsThereIsNoSkippedKey(t *testing.T) {
	var buf bytes.Buffer

	require.NoError(t, json.Write(&buf, nil, nil))

	assert.JSONEq(t, `{"projects":[]}`, buf.String())
}
