package github_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/infrastructure/github"
)

type sentCheck struct {
	Conclusion string `json:"conclusion"`
	Output     struct {
		Title       string `json:"title"`
		Summary     string `json:"summary"`
		Annotations []struct {
			Path            string `json:"path"`
			StartLine       int    `json:"start_line"`
			EndLine         int    `json:"end_line"`
			AnnotationLevel string `json:"annotation_level"`
			Title           string `json:"title"`
			Message         string `json:"message"`
		} `json:"annotations"`
	} `json:"output"`
}

func sentFor(t *testing.T, report reportchecks.Report) sentCheck {
	t.Helper()
	var sent sentCheck
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		readJSON(t, request, &sent)
		writer.WriteHeader(http.StatusCreated)
		writeBody(t, writer, `{"id": 1, "html_url": "https://example.test/1"}`)
	}))
	defer server.Close()
	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	_, err = publisher.Publish(context.Background(), report)
	require.NoError(t, err)
	return sent
}

func commentFor(t *testing.T, report reportchecks.Report) string {
	t.Helper()
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet {
			writeBody(t, writer, `[]`)
			return
		}
		var posted struct {
			Body string `json:"body"`
		}
		readJSON(t, request, &posted)
		body = posted.Body
		writer.WriteHeader(http.StatusCreated)
		writeBody(t, writer, `{"id": 1}`)
	}))
	defer server.Close()
	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	require.NoError(t, publisher.UpsertComment(context.Background(), 7, report))
	return body
}

func TestTheTitleSaysWhetherTheGatePassed(t *testing.T) {
	assert.Equal(t, "Gavel: quality gate failed", sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure}).Output.Title)
	assert.Equal(t, "Gavel: quality gate passed", sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionSuccess}).Output.Title)
}

func TestAVerdictThatCouldNotBeReadIsNamedInTheSummary(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects:   []reportchecks.Project{{Name: "core", Passed: true}},
		Unreadable: []string{"web"},
	})

	assert.Contains(t, sent.Output.Summary, "`web`")
	assert.Contains(t, sent.Output.Summary, "gavel judge")
	assert.Contains(t, sent.Output.Summary, "### Verdicts that could not be read")
}

func TestSeverityMapsToAnnotationLevel(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure, Findings: []reportchecks.Finding{
		{Severity: "error", Path: "a.go", Line: 1},
		{Severity: "WARNING", Path: "b.go", Line: 2},
		{Severity: "note", Path: "c.go", Line: 3},
		{Severity: " Error ", Path: "d.go", Line: 4},
		{Severity: "", Path: "e.go", Line: 5},
	}})

	levels := make([]string, 0, len(sent.Output.Annotations))
	for _, each := range sent.Output.Annotations {
		levels = append(levels, each.AnnotationLevel)
	}
	assert.Equal(t, []string{"failure", "warning", "notice", "failure", "notice"}, levels)
}

func TestAnnotationCarriesFileLineMessageAndTitle(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure, Findings: []reportchecks.Finding{
		{Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", Path: "core/x.go", Line: 10, Message: "unchecked error"},
	}})

	require.Len(t, sent.Output.Annotations, 1)
	annotation := sent.Output.Annotations[0]
	assert.Equal(t, "core/x.go", annotation.Path)
	assert.Equal(t, 10, annotation.StartLine)
	assert.Equal(t, 10, annotation.EndLine)
	assert.Equal(t, "unchecked error", annotation.Message)
	assert.Equal(t, "golangci-lint (errcheck)", annotation.Title)
}

func TestTheTitleOfAnAnnotationNamesTheToolAndTheRuleWhenItHasThem(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure, Findings: []reportchecks.Finding{
		{Tool: "revive", Path: "a.go", Line: 1},
		{RuleID: "R1", Path: "b.go", Line: 2},
	}})

	require.Len(t, sent.Output.Annotations, 2)
	assert.Equal(t, "revive", sent.Output.Annotations[0].Title)
	assert.Equal(t, "R1", sent.Output.Annotations[1].Title)
}

func TestZeroLineIsClampedToGitHubMinimum(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure, Findings: []reportchecks.Finding{
		{Severity: "error", Path: "core/x.go", Line: 0},
	}})

	require.Len(t, sent.Output.Annotations, 1)
	assert.Equal(t, 1, sent.Output.Annotations[0].StartLine)
	assert.Equal(t, 1, sent.Output.Annotations[0].EndLine)
}

func TestSummaryListsProjectsCoverageAndViolations(t *testing.T) {
	coverage := 94.6
	sent := sentFor(t, reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects: []reportchecks.Project{
			{Name: "core", Passed: true, Fixed: 2, Coverage: &coverage},
			{Name: "web", Passed: false, New: 3},
		},
		Violations: []reportchecks.Violation{{Rule: "deny", SourcePkg: "web/a", TargetPkg: "web/b", Message: "forbidden import"}},
	})

	assert.Equal(t, "## Gavel verdict\n\n"+
		"| Project | Verdict | New | Fixed | Coverage |\n"+
		"|---------|---------|-----|-------|----------|\n"+
		"| core | ✅ pass | 0 | 2 | 94.6% |\n"+
		"| web | ❌ fail | 3 | 0 | — |\n"+
		"\n### Architecture violations\n\n"+
		"- `web/a` → `web/b` (deny): forbidden import\n", sent.Output.Summary)
}

func TestBridgeFindingAnnotationIsMarkedAndCatalogIsNot(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure, Findings: []reportchecks.Finding{
		{Tool: "shellcheck", RuleID: "SC2086", Severity: "warning", Path: "a.sh", Line: 2, Message: "quote it", Provenance: "bridge"},
		{Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", Path: "a.go", Line: 3, Message: "unchecked", Provenance: "catalog"},
		{Tool: "legacy", RuleID: "R", Severity: "error", Path: "b.go", Line: 4, Message: "no provenance"},
	}})

	require.Len(t, sent.Output.Annotations, 3)
	assert.Equal(t, "quote it (bridge — not guaranteed by gavel)", sent.Output.Annotations[0].Message)
	assert.Equal(t, "shellcheck (SC2086)", sent.Output.Annotations[0].Title)
	assert.Equal(t, "unchecked", sent.Output.Annotations[1].Message)
	assert.Equal(t, "no provenance", sent.Output.Annotations[2].Message)
}

func TestSummaryOfACircleBetweenLayersHasNoArrowToNowhere(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects:   []reportchecks.Project{{Name: "web"}},
		Violations: []reportchecks.Violation{{Rule: "detect_cycles", SourcePkg: "application,platform", Message: "circle"}},
	})

	assert.Contains(t, sent.Output.Summary, "`application,platform` (detect_cycles): circle")
	assert.NotContains(t, sent.Output.Summary, "→")
}

func TestTheCommentIsTheSummaryOfTheCheck(t *testing.T) {
	report := reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionSuccess,
		Projects: []reportchecks.Project{{Name: "core", Passed: true}},
	}

	body := commentFor(t, report)

	assert.Contains(t, body, "<!-- gavel-report -->")
	assert.Contains(t, body, sentFor(t, report).Output.Summary)
	assert.Contains(t, body, "Gavel verdict")
}
