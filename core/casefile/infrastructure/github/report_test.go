package github_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/infrastructure/github"
	"github.com/usegavel/gavel/core/casefile/judgeworkspacetest"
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

func TestTheTitleTellsAGateThatFailedFromAVerdictThatCouldNotBeRead(t *testing.T) {
	failed := reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects: []reportchecks.Project{{Name: "core", Passed: false}}}
	unreadable := reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects: []reportchecks.Project{{Name: "core", Passed: true}}, Unreadable: []string{"web"}}
	both := failed
	both.Unreadable = []string{"web"}

	assert.Equal(t, "Gavel: quality gate failed", sentFor(t, failed).Output.Title)
	assert.Equal(t, "Gavel: a verdict could not be read", sentFor(t, unreadable).Output.Title)
	assert.Equal(t, "Gavel: quality gate failed", sentFor(t, both).Output.Title)
}

func TestAPassThatCameFromAnIncompleteAnalysisSaysItInTheTitleAndTheNotesSayWhatWasNotAnalysed(t *testing.T) {
	report := reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionSuccess,
		Projects: []reportchecks.Project{
			{Name: "core", Passed: true, Compared: true, AnalysisIncomplete: true, Incomplete: []reportchecks.ToolFailure{
				{Tool: "revive", Reason: "timed out after 5m"},
				{Tool: "gosec", Reason: "could not read the config", Degraded: true},
			}, Notes: []reportchecks.Note{
				{Code: "tool_failed", Text: "Analysis incomplete — revive did not report: timed out after 5m; this is not a pass."},
				{Code: "tool_incomplete", Text: "Analysis incomplete — gosec analysed only part of the project: could not read the config; this is not a pass."},
			}},
			{Name: "web", Passed: true, Compared: true},
		},
	}

	sent := sentFor(t, report)

	assert.Equal(t, reportchecks.ConclusionSuccess, sent.Conclusion)
	assert.Equal(t, "Gavel: quality gate passed, analysis incomplete", sent.Output.Title)
	assert.Contains(t, sent.Output.Summary, "- `core`: Analysis incomplete — revive did not report: timed out after 5m; this is not a pass.")
	assert.Contains(t, sent.Output.Summary, "- `core`: Analysis incomplete — gosec analysed only part of the project: could not read the config; this is not a pass.")
	assert.Contains(t, commentFor(t, report), "- `core`: Analysis incomplete — revive did not report")
}

func TestAnAbsoluteRunIsNotPresentedAsFindingsThatAreNew(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects: []reportchecks.Project{
			{Name: "core", Passed: false, Absolute: true, New: 40},
			{Name: "web", Passed: true, Compared: true},
		},
	})

	assert.Contains(t, sent.Output.Summary, "| core | ❌ fail | — | — | — |")
	assert.NotContains(t, sent.Output.Summary, "Not compared")
	assert.NotContains(t, sent.Output.Summary, "No baseline to compare with")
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
			{Name: "core", Passed: true, Fixed: 2, Compared: true, Coverage: &coverage},
			{Name: "web", Passed: false, New: 3, Compared: true},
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

func TestSummaryDoesNotSayHowManyWereFixedWhenItIsNotKnown(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionSuccess,
		Projects: []reportchecks.Project{{Name: "core", Passed: true, New: 1, Compared: true, WhyFixedUnknown: "the run is over part of the project"}},
	})

	assert.Contains(t, sent.Output.Summary, "| core | ✅ pass | 1 | — | — |\n")
}

func TestSummaryOfAFirstRunCountsEverythingAsNewAndTheNoteSaysThereWasNothingToCompareWith(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects: []reportchecks.Project{
			{Name: "core", Passed: true, Compared: true},
			{Name: "web", Passed: false, New: 3, Notes: []reportchecks.Note{{Code: "no_baseline", Text: "No baseline to compare with: every finding counts as new."}}},
		},
	})

	assert.Equal(t, "## Gavel verdict\n\n"+
		"| Project | Verdict | New | Fixed | Coverage |\n"+
		"|---------|---------|-----|-------|----------|\n"+
		"| core | ✅ pass | 0 | 0 | — |\n"+
		"| web | ❌ fail | 3 | — | — |\n"+
		"\n### Notes\n\n"+
		"- `web`: No baseline to compare with: every finding counts as new.\n", sent.Output.Summary)
}

func TestTheCoverageOfTheSummaryIsRoundedDownLikeTheRule(t *testing.T) {
	coverage := 79.96

	sent := sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "abc", Projects: []reportchecks.Project{{Name: "core", Compared: true, Coverage: &coverage}}})

	assert.Contains(t, sent.Output.Summary, "| 79.9% |")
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

const (
	summaryLimit = 65535
	commentLimit = 65536
	messageLimit = 65536
	titleLimit   = 255
)

func manyViolations(count int) []reportchecks.Violation {
	violations := make([]reportchecks.Violation, 0, count)
	for index := range count {
		violations = append(violations, reportchecks.Violation{
			Rule: "deny", SourcePkg: fmt.Sprintf("web/a%d", index), TargetPkg: "web/b", Message: strings.Repeat("é", 500),
		})
	}
	return violations
}

func reportWithTooManyViolations() reportchecks.Report {
	return reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects:   []reportchecks.Project{{Name: "core", Passed: false, New: 1, Compared: true}},
		Violations: manyViolations(200),
		Unreadable: []string{"web"},
	}
}

func TestASummaryTooLongForGitHubListsWhatFitsAndSaysHowManyAreLeftOut(t *testing.T) {
	summary := sentFor(t, reportWithTooManyViolations()).Output.Summary

	assert.LessOrEqual(t, len(summary), summaryLimit)
	assert.True(t, utf8.ValidString(summary))
	listed := strings.Count(summary, "\n- `web/a")
	require.Positive(t, listed)
	assert.Contains(t, summary, fmt.Sprintf("- … and %d more architecture violations\n", 200-listed))
}

func TestWhatIsLeftOutOfALongSummaryIsNeverTheTableNorTheUnreadableVerdicts(t *testing.T) {
	summary := sentFor(t, reportWithTooManyViolations()).Output.Summary

	assert.Contains(t, summary, "| core | ❌ fail | 1 | 0 | — |")
	assert.Contains(t, summary, "### Verdicts that could not be read")
	assert.Contains(t, summary, "- `web`")
}

func TestACommentTooLongForGitHubIsCutTheSameWay(t *testing.T) {
	body := commentFor(t, reportWithTooManyViolations())

	assert.LessOrEqual(t, len(body), commentLimit)
	assert.True(t, utf8.ValidString(body))
	assert.Contains(t, body, "<!-- gavel-report -->")
	assert.Contains(t, body, "more architecture violations")
	assert.Contains(t, body, "- `web`")
}

func manyNotes(count int) []reportchecks.Note {
	notes := make([]reportchecks.Note, 0, count)
	for index := range count {
		notes = append(notes, reportchecks.Note{Code: "tool_failed", Text: fmt.Sprintf("Analysis incomplete — tool%d did not report: %s", index, strings.Repeat("é", 1500))})
	}
	return notes
}

func manyNames(count int) []string {
	names := make([]string, 0, count)
	for index := range count {
		names = append(names, fmt.Sprintf("project-%d-%s", index, strings.Repeat("ñ", 400)))
	}
	return names
}

func reportWithEverythingLong() reportchecks.Report {
	return reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects:   []reportchecks.Project{{Name: "core", Passed: false, New: 1, Compared: true, Notes: manyNotes(100)}},
		Violations: manyViolations(200),
		Unreadable: manyNames(200),
	}
}

func TestWhateverIsLongTheSummaryAndTheCommentRespectTheLimitAndKeepTheTable(t *testing.T) {
	report := reportWithEverythingLong()

	summary := sentFor(t, report).Output.Summary
	body := commentFor(t, report)

	assert.LessOrEqual(t, len(summary), summaryLimit)
	assert.LessOrEqual(t, len(body), commentLimit)
	assert.True(t, utf8.ValidString(summary))
	assert.True(t, utf8.ValidString(body))
	assert.Contains(t, summary, "| core | ❌ fail | 1 | 0 | — |")
	assert.Contains(t, summary, "### Notes")
	assert.Contains(t, summary, "### Architecture violations")
	assert.Contains(t, summary, "### Verdicts that could not be read")
	assert.Regexp(t, `- … and \d+ more notes\n`, summary)
	assert.Regexp(t, `- … and \d+ more verdicts that could not be read\n`, summary)
	assert.Regexp(t, `- … and \d+ more architecture violations\n`, summary)
	assert.Contains(t, summary, "Run `gavel judge` again.")
}

func TestTheFirstNotesAreTheOnesThatStay(t *testing.T) {
	summary := sentFor(t, reportWithEverythingLong()).Output.Summary

	assert.Contains(t, summary, "tool0 did not report")
	assert.NotContains(t, summary, "tool99 did not report")
}

func TestOneNoteLongerThanTheSummaryIsCutAndTheSummaryStillFits(t *testing.T) {
	report := reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects: []reportchecks.Project{{Name: strings.Repeat("p", 70000), Passed: false, Notes: []reportchecks.Note{{Code: "tool_failed", Text: strings.Repeat("x", 90000)}}}}}

	summary := sentFor(t, report).Output.Summary

	assert.LessOrEqual(t, len(summary), summaryLimit)
	assert.Contains(t, summary, "### Notes")
	assert.Contains(t, summary, "| Project | Verdict |")
}

func TestASummaryThatFitsIsNotCut(t *testing.T) {
	report := reportWithTooManyViolations()
	report.Violations = manyViolations(3)

	summary := sentFor(t, report).Output.Summary

	assert.NotContains(t, summary, "more architecture violations")
	assert.Equal(t, 3, strings.Count(summary, "\n- `web/a"))
}

func TestAnAnnotationMessageAndTitleAreCutToWhatGitHubAccepts(t *testing.T) {
	sent := sentFor(t, reportchecks.Report{Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure, Findings: []reportchecks.Finding{
		{Tool: strings.Repeat("é", 300), RuleID: "R", Severity: "error", Path: "a.go", Line: 1, Message: strings.Repeat("é", 40000)},
	}})

	require.Len(t, sent.Output.Annotations, 1)
	annotation := sent.Output.Annotations[0]
	assert.LessOrEqual(t, len(annotation.Message), messageLimit)
	assert.LessOrEqual(t, len(annotation.Title), titleLimit)
	assert.True(t, utf8.ValidString(annotation.Message))
	assert.True(t, utf8.ValidString(annotation.Title))
	assert.NotEmpty(t, annotation.Message)
}

type storedAsItWasJudged struct{ loaded []storedverdicts.Verdict }

func (storedAsItWasJudged) Forget(context.Context, string, []string) error { return nil }

func (storedAsItWasJudged) Leave(context.Context, string, []storedverdicts.Unfinished) error {
	return nil
}

func (storedAsItWasJudged) Finish(context.Context, string, []storedverdicts.Unfinished) error {
	return nil
}

func (storedAsItWasJudged) Unfinished(context.Context, string) ([]storedverdicts.Unfinished, error) {
	return nil, nil
}

func (storedAsItWasJudged) Save(context.Context, string, []storedverdicts.Verdict) error { return nil }

func (stored storedAsItWasJudged) Load(context.Context, string) (storedverdicts.Loaded, error) {
	return storedverdicts.Loaded{Verdicts: stored.loaded}, nil
}

func TestEveryNoteOfEveryProjectIsInTheSummaryAndInTheComment(t *testing.T) {
	projects := judgeworkspacetest.ProjectsWithEveryNote(t)
	for index := range projects {
		projects[index].UncommittedChanges = nil
	}
	verdicts := make([]storedverdicts.Verdict, 0, len(projects))
	for _, project := range projects {
		verdicts = append(verdicts, project.Stored())
	}
	var summary, comment string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var sent struct {
			Output struct {
				Summary string `json:"summary"`
			} `json:"output"`
			Body string `json:"body"`
		}
		if request.Method != http.MethodGet {
			readJSON(t, request, &sent)
		}
		switch {
		case strings.HasSuffix(request.URL.Path, "/check-runs"):
			summary = sent.Output.Summary
			writer.WriteHeader(http.StatusCreated)
			writeBody(t, writer, `{"id": 1, "html_url": "https://example.test/1"}`)
		case request.Method == http.MethodGet:
			writeBody(t, writer, `[]`)
		default:
			comment = sent.Body
			writer.WriteHeader(http.StatusCreated)
			writeBody(t, writer, `{"id": 2}`)
		}
	}))
	defer server.Close()
	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)

	_, err = reportchecks.NewHandler(storedAsItWasJudged{loaded: verdicts}, publisher).Execute(context.Background(), mustCommand(t, reportchecks.WithPullRequest(3)), skippedNothing{})

	require.NoError(t, err)
	for _, text := range judgeworkspacetest.EveryNoteText(projects) {
		assert.Contains(t, summary, text)
		assert.Contains(t, comment, text)
	}
}

type skippedNothing struct{}

func (skippedNothing) Skipped(string) error { return nil }

func mustCommand(t *testing.T, options ...reportchecks.CommandOption) reportchecks.Command {
	t.Helper()
	command, err := reportchecks.NewCommand("/repo", options...)
	require.NoError(t, err)
	return command
}

func TestAProjectThatWasNotJudgedIsNamedInTheTitleAndHasNoFigures(t *testing.T) {
	one := reportchecks.Report{
		Name: "gavel", HeadSHA: "h", Conclusion: reportchecks.ConclusionFailure,
		Projects: []reportchecks.Project{
			{Name: "core", Passed: true, Compared: true},
			{Name: "ghost", Passed: false, NotJudged: true, Notes: []reportchecks.Note{{Code: "not_judged", Text: "Project ghost was not judged: no target."}}},
		},
	}
	two := one
	two.Projects = append(append([]reportchecks.Project{}, one.Projects...), reportchecks.Project{Name: "phantom", NotJudged: true})

	sent := sentFor(t, one)

	assert.Equal(t, "Gavel: 1 project could not be judged", sent.Output.Title)
	assert.Equal(t, "Gavel: 2 projects could not be judged", sentFor(t, two).Output.Title)
	assert.Contains(t, sent.Output.Summary, "| ghost | ❌ not judged | — | — | — |")
	assert.Contains(t, sent.Output.Summary, "- `ghost`: Project ghost was not judged: no target.")
}
