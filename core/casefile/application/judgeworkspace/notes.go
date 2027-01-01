package judgeworkspace

import (
	"fmt"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

type NoteCode string

const (
	NoteNobodyLooked              NoteCode = "nobody_looked"
	NoteToolFailed                NoteCode = "tool_failed"
	NoteToolIncomplete            NoteCode = "tool_incomplete"
	NoteBuildFailed               NoteCode = "build_failed"
	NoteToolAnalysedNothing       NoteCode = "tool_analysed_nothing"
	NoteCoverageNotMeasured       NoteCode = "coverage_not_measured"
	NoteCoverageIncomplete        NoteCode = "coverage_incomplete"
	NoteChangedLinesUnknown       NoteCode = "changed_lines_unknown"
	NoteNoBaselineForFindings     NoteCode = "no_baseline"
	NoteNoBaselineForArchitecture NoteCode = "no_architecture_baseline"
	NoteAbsoluteRun               NoteCode = "absolute_run"
	NoteAcceptedNotLookedAt       NoteCode = "accepted_not_looked_at"
	NoteNoQualityGate             NoteCode = "no_quality_gate"
	NoteNotFiled                  NoteCode = "pull_request_not_filed"
	NoteUncommittedChanges        NoteCode = "uncommitted_changes"
	NoteNoBranch                  NoteCode = "no_branch"
	NoteNotJudged                 NoteCode = storedverdicts.NoteNotJudged
)

func AllNoteCodes() []NoteCode {
	return []NoteCode{
		NoteNobodyLooked,
		NoteToolFailed,
		NoteToolIncomplete,
		NoteBuildFailed,
		NoteToolAnalysedNothing,
		NoteCoverageNotMeasured,
		NoteCoverageIncomplete,
		NoteChangedLinesUnknown,
		NoteNoBaselineForFindings,
		NoteNoBaselineForArchitecture,
		NoteAbsoluteRun,
		NoteAcceptedNotLookedAt,
		NoteNoQualityGate,
		NoteNotFiled,
		NoteUncommittedChanges,
		NoteNoBranch,
		NoteNotJudged,
	}
}

type Note struct {
	code NoteCode
	text string
}

func NewNote(code NoteCode, text string) Note { return Note{code: code, text: text} }

func (note Note) Code() NoteCode { return note.code }

func (note Note) Text() string { return note.text }

const (
	notAPass       = "this is not a pass, and an absence of findings does not mean the code is clean"
	noCoverageData = "the run produced no coverage data"
)

func (r ProjectResult) changedLinesUnknown() string {
	if r.ComparedBranch == "" {
		return "The lines changed since the default branch could not be determined"
	}
	return fmt.Sprintf("The lines changed since the default branch (%s) could not be determined", r.ComparedBranch)
}

func (r ProjectResult) branchMissingText() string {
	text := r.changedLinesUnknown() + ": fetch that branch (fetch-depth: 0 in CI) or "
	if r.ServerProjectKey != "" && r.ComparedBranch != "" {
		return text + fmt.Sprintf("change it on the server, which follows it and not gavel.yaml: PUT /api/v1/projects/%s/default-branch.", r.ServerProjectKey)
	}
	return text + "set default_branch in gavel.yaml."
}

func firstReason(reason string) string {
	if line := firstLine(reason); line != "" {
		return ": " + line
	}
	return ""
}

func (r ProjectResult) Notes() []Note {
	if !r.Judged() {
		return append(append([]Note{{code: NoteNotJudged, text: sentence(fmt.Sprintf("Project %s was not judged: %s", r.Name, firstLine(r.NotJudged)))}}, r.uncommittedNotes()...), r.noBranchNotes()...)
	}
	var notes []Note
	notes = append(notes, r.lookingNotes()...)
	notes = append(notes, r.toolNotes()...)
	if r.BuildWarning != "" {
		notes = append(notes, Note{code: NoteBuildFailed, text: sentence("The bazel build had failures, so results may be incomplete and the verdict is unreliable: " + firstLine(r.BuildWarning))})
	}
	notes = append(notes, r.unanalysedNote()...)
	notes = append(notes, r.coverageNotes()...)
	notes = append(notes, r.comparisonNotes()...)
	notes = append(notes, r.gateNotes()...)
	notes = append(notes, r.filingNotes()...)
	notes = append(notes, r.uncommittedNotes()...)
	notes = append(notes, r.noBranchNotes()...)
	return notes
}

func (r ProjectResult) noBranchNotes() []Note {
	if !r.MissingBranch.Missing() {
		return nil
	}
	return []Note{{code: NoteNoBranch, text: r.MissingBranch.noteText()}}
}

func (r ProjectResult) uncommittedNotes() []Note {
	if len(r.UncommittedChanges) == 0 {
		return nil
	}
	kept := "`gavel report` will not publish this run"
	if r.ServerProjectKey != "" {
		kept = "This run was not sent to the server"
	}
	return []Note{{code: NoteUncommittedChanges, text: sentence(kept + ", because it judged changes that are not committed (" + storedverdicts.NamedFiles(r.UncommittedChanges) + "): commit them and judge again to publish it")}}
}

func (r ProjectResult) CoverageWarning() string {
	var texts []string
	for _, note := range r.Notes() {
		switch note.code {
		case NoteCoverageNotMeasured, NoteCoverageIncomplete, NoteChangedLinesUnknown:
			texts = append(texts, note.text)
		}
	}
	return strings.Join(texts, " ")
}

func (r ProjectResult) lookingNotes() []Note {
	if !r.NobodyLooked() || r.BuildWarning != "" {
		return nil
	}
	if r.TargetFile != "" {
		return []Note{{code: NoteNobodyLooked, text: nobodyLooksAtFile(r.Name, r.TargetFile)}}
	}
	return []Note{{code: NoteNobodyLooked, text: fmt.Sprintf("No analyzer looked for findings in %s: 0 findings does not mean that the code is clean.", r.Name)}}
}

func (r ProjectResult) toolNotes() []Note {
	notes := make([]Note, 0, len(r.ToolFailures))
	for _, failed := range r.ToolFailures {
		tool := failed.Tool
		if evidencedto.IsBridge(failed.Provenance) {
			tool += " [" + evidencedto.BridgeLabel + "]"
		}
		if failed.Degraded {
			notes = append(notes, Note{code: NoteToolIncomplete, text: sentence(fmt.Sprintf("Analysis incomplete — %s analysed only part of the project: %s; %s", tool, firstLine(failed.Reason), notAPass))})
			continue
		}
		notes = append(notes, Note{code: NoteToolFailed, text: sentence(fmt.Sprintf("Analysis incomplete — %s did not report: %s; %s", tool, firstLine(failed.Reason), notAPass))})
	}
	return notes
}

func (r ProjectResult) unanalysedNote() []Note {
	if r.TargetFile != "" || r.BuildWarning != "" {
		return nil
	}
	var tools []string
	for _, tool := range r.UnanalyzedTools {
		if !slices.ContainsFunc(r.ToolFailures, func(failed evidencedto.ToolFailure) bool { return failed.Tool == tool }) {
			tools = append(tools, tool)
		}
	}
	if len(tools) == 0 {
		return nil
	}
	return []Note{{code: NoteToolAnalysedNothing, text: fmt.Sprintf("Project %s enables %s, but no analyzable targets were found: those tools produced zero findings and are not covered by this verdict.", r.Name, strings.Join(tools, ", "))}}
}

func (r ProjectResult) coverageNotes() []Note {
	if r.CoverageSkipped {
		return nil
	}
	var notes []Note
	if r.NoCoverageData {
		notes = append(notes, Note{code: NoteCoverageNotMeasured, text: sentence("Coverage was not measured: " + r.whyCoverageWasNotMeasured())})
	}
	for _, note := range r.CoverageNotes {
		if note.Kind.makesCoverageIncomplete() && !r.NoCoverageData {
			notes = append(notes, Note{code: NoteCoverageIncomplete, text: sentence(note.text())})
		}
	}
	for _, note := range r.CoverageNotes {
		switch note.Kind {
		case ChangedLinesBranchMissing:
			notes = append(notes, Note{code: NoteChangedLinesUnknown, text: r.branchMissingText()})
		case ChangedLinesUndetermined:
			notes = append(notes, Note{code: NoteChangedLinesUnknown, text: sentence(r.changedLinesUnknown() + firstReason(note.Reason))})
		}
	}
	return notes
}

func (r ProjectResult) whyCoverageWasNotMeasured() string {
	var reasons []string
	for _, note := range r.CoverageNotes {
		if note.Kind != ChangedLinesUndetermined && note.Kind != ChangedLinesBranchMissing {
			reasons = append(reasons, lowerFirst(note.text()))
		}
	}
	if len(reasons) > 0 {
		return strings.Join(reasons, "; ")
	}
	for _, subtype := range []string{"tests", "coverage"} {
		for _, ruling := range r.Rulings {
			if ruling.Subtype == subtype && !ruling.Passed && ruling.Detail != "" {
				return strings.TrimPrefix(ruling.Detail, "coverage was not measured: ")
			}
		}
	}
	return noCoverageData
}

func NoQualityGateText(project string) string {
	return fmt.Sprintf("No quality gate is set for %s: nothing was demanded, so PASS says nothing of its quality, and no new finding is accepted.", project)
}

func (r ProjectResult) gateNotes() []Note {
	if r.GateFrom != preparegate.FromNone {
		return nil
	}
	return []Note{{code: NoteNoQualityGate, text: NoQualityGateText(r.Name)}}
}

func (r ProjectResult) filingNotes() []Note {
	if r.PullRequestNotFiled == "" {
		return nil
	}
	return []Note{{code: NoteNotFiled, text: sentence("The pull request was not filed: " + r.PullRequestNotFiled)}}
}

func (r ProjectResult) comparisonNotes() []Note {
	var notes []Note
	if r.Newness.Findings == NoBaseline {
		notes = append(notes, Note{code: NoteNoBaselineForFindings, text: "No baseline to compare with: every finding counts as new."})
	}
	if r.Newness.Violations == NoBaseline && r.ArchitectureCollected {
		notes = append(notes, Note{code: NoteNoBaselineForArchitecture, text: "No baseline of the architecture to compare with: every violation counts as new."})
	}
	if r.Newness.Findings == AbsoluteRun {
		notes = append(notes, Note{code: NoteAbsoluteRun, text: "Not compared: absolute run, so nothing counts as new or accepted."})
	}
	return append(notes, r.notLookedAtNotes()...)
}

func (r ProjectResult) notLookedAtNotes() []Note {
	if len(r.NotLookedAt) == 0 {
		return nil
	}
	places := "places"
	if len(r.NotLookedAt) == 1 {
		places = "place"
	}
	return []Note{{code: NoteAcceptedNotLookedAt, text: fmt.Sprintf("This run did not look at %d %s with accepted findings or violations, for example %s: what is accepted there stays in the baseline and is not counted as fixed.", len(r.NotLookedAt), places, r.NotLookedAt[0].Place)}}
}

func (note CoverageNote) text() string {
	text := coverageNoteTexts[note.Kind]
	if reason := firstLine(note.Reason); reason != "" {
		text += ": " + reason
	}
	return text
}

var coverageNoteTexts = map[CoverageNoteKind]string{
	CoverageIncompleteTestsFailed: "Coverage is incomplete — some tests failed",
	CoverageNoTests:               "No tests found for coverage",
	CoverageRunPartial:            "The coverage run had partial failures, so coverage may be incomplete",
	CoverageNothingToCount:        "the coverage report had no line to count",
	TestRunIncomplete:             "The test run did not complete, so coverage may be incomplete",
}

func lowerFirst(text string) string {
	if text == "" {
		return text
	}
	return strings.ToLower(text[:1]) + text[1:]
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(line)
}

func sentence(text string) string {
	if strings.HasSuffix(text, ".") {
		return text
	}
	return text + "."
}
