package judgeworkspace

import "github.com/usegavel/gavel/core/casefile/application/collectevidence"

type CoverageNoteKind string

type CoverageNote struct {
	Kind   CoverageNoteKind
	Reason string
}

const (
	CoverageIncompleteTestsFailed CoverageNoteKind = "coverage_incomplete_tests_failed"
	CoverageNoTests               CoverageNoteKind = "coverage_no_tests"
	CoverageRunPartial            CoverageNoteKind = "coverage_run_partial"
	CoverageNothingToCount        CoverageNoteKind = "coverage_nothing_to_count"
	ChangedLinesUndetermined      CoverageNoteKind = "changed_lines_undetermined"
	ChangedLinesBranchMissing     CoverageNoteKind = "changed_lines_branch_missing"
	TestRunIncomplete             CoverageNoteKind = "test_run_incomplete"
)

func (kind CoverageNoteKind) makesCoverageIncomplete() bool {
	switch kind {
	case CoverageIncompleteTestsFailed, CoverageNoTests, CoverageRunPartial, TestRunIncomplete:
		return true
	case CoverageNothingToCount, ChangedLinesUndetermined, ChangedLinesBranchMissing:
	}
	return false
}

func (r ProjectResult) CoverageIncomplete() bool {
	if r.BuildWarning != "" || r.CoverageLostToFailedTests {
		return true
	}
	for _, note := range r.CoverageNotes {
		if note.Kind.makesCoverageIncomplete() {
			return true
		}
	}
	return false
}

func notesOf(collected collectevidence.Result) []CoverageNote {
	var notes []CoverageNote
	if kind, noted := coverageNote(collected.CoverageWarning, collected.NoCoverageData); noted {
		notes = append(notes, CoverageNote{Kind: kind, Reason: collected.CoverageReason})
	}
	if collected.CoverageEmpty {
		notes = append(notes, CoverageNote{Kind: CoverageNothingToCount})
	}
	if collected.NewCodeUnmeasured {
		kind := ChangedLinesUndetermined
		if collected.NewCodeBranchMissing {
			kind = ChangedLinesBranchMissing
		}
		notes = append(notes, CoverageNote{Kind: kind, Reason: collected.NewCodeReason})
	}
	if collected.Tests == collectevidence.TestsIncomplete {
		notes = append(notes, CoverageNote{Kind: TestRunIncomplete, Reason: reasonNotSaid(notes, collected.CoverageReason)})
	}
	return notes
}

func coverageNote(kind collectevidence.CoverageWarning, coverageMissing bool) (CoverageNoteKind, bool) {
	switch kind {
	case collectevidence.CoverageWarningTestsFailed:
		if coverageMissing {
			return "", false
		}
		return CoverageIncompleteTestsFailed, true
	case collectevidence.CoverageWarningNoTests:
		return CoverageNoTests, true
	case collectevidence.CoverageWarningPartial:
		return CoverageRunPartial, true
	case collectevidence.CoverageWarningNone:
	}
	return "", false
}

func reasonNotSaid(said []CoverageNote, reason string) string {
	for _, note := range said {
		if note.Reason != "" {
			return ""
		}
	}
	return reason
}
