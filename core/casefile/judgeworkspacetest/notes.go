package judgeworkspacetest

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

func ProjectsWithEveryNote(tb testing.TB) []judgeworkspace.ProjectResult {
	tb.Helper()
	unmeasured := judgeworkspace.ProjectResult{
		Name:                  "core",
		Verdict:               "fail",
		CommitSHA:             "c0ffee",
		GateFrom:              "none",
		ArchitectureCollected: true,
		NoCoverageData:        true,
		Newness:               judgeworkspace.Newness{Findings: judgeworkspace.NoBaseline, Violations: judgeworkspace.NoBaseline},
		UnanalyzedTools:       []string{"pmd"},
		ToolFailures: []evidencedto.ToolFailure{
			{Tool: "golangci-lint", Reason: "the linter crashed", Provenance: "catalog"},
			{Tool: "shellcheck", Reason: "no SARIF produced", Degraded: true, Provenance: "bridge"},
		},
		CoverageNotes: []judgeworkspace.CoverageNote{
			{Kind: judgeworkspace.CoverageRunPartial, Reason: "//pkg:lib has no instrumented line"},
			{Kind: judgeworkspace.ChangedLinesUndetermined},
		},
	}
	absolute := judgeworkspace.ProjectResult{
		Name:                "web",
		Verdict:             "pass",
		CommitSHA:           "c0ffee",
		ReportedTools:       []string{"eslint"},
		PullRequestNotFiled: "the server is down",
		UncommittedChanges:  []string{"web/app.ts", "web/app_test.ts"},
		MissingBranch:       judgeworkspace.BranchMissingJudgedHere,
		Newness:             judgeworkspace.Newness{Findings: judgeworkspace.AbsoluteRun, Violations: judgeworkspace.AbsoluteRun},
		CoverageNotes:       []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageIncompleteTestsFailed, Reason: "//web:test failed"}},
	}
	broken := judgeworkspace.ProjectResult{
		Name:         "api",
		Verdict:      "fail",
		CommitSHA:    "c0ffee",
		BuildWarning: "the build failed for //api:lib: api/lib.go:3:14: syntax error: unexpected {, expected )",
		NotLookedAt:  []finalize.NotLookedAt{{Source: "golangci-lint", Place: "api/skipped.go"}},
		Newness:      judgeworkspace.Newness{Findings: judgeworkspace.Compared, Violations: judgeworkspace.Compared},
		CoverageNotes: []judgeworkspace.CoverageNote{
			{Kind: judgeworkspace.TestRunIncomplete},
		},
	}
	unjudged := judgeworkspace.ProjectResult{
		Name:      "ghost",
		Verdict:   "fail",
		CommitSHA: "c0ffee",
		NotJudged: "no target matches //ghost/...: check the pattern of the project in gavel.yaml",
	}
	projects := []judgeworkspace.ProjectResult{unmeasured, absolute, broken, unjudged}

	var seen []judgeworkspace.NoteCode
	for _, project := range projects {
		for _, note := range project.Notes() {
			if !slices.Contains(seen, note.Code()) {
				seen = append(seen, note.Code())
			}
		}
	}
	require.ElementsMatch(tb, judgeworkspace.AllNoteCodes(), seen, "the projects of the fixture must raise every note there is")
	return projects
}

func EveryNoteText(projects []judgeworkspace.ProjectResult) []string {
	var texts []string
	for _, project := range projects {
		for _, note := range project.Notes() {
			texts = append(texts, note.Text())
		}
	}
	return texts
}
