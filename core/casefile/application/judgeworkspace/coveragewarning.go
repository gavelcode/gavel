package judgeworkspace

import "github.com/usegavel/gavel/core/casefile/application/collectevidence"

type CoverageNote string

const (
	CoverageIncompleteTestsFailed CoverageNote = "coverage_incomplete_tests_failed"
	CoverageNoTests               CoverageNote = "coverage_no_tests"
	CoverageRunPartial            CoverageNote = "coverage_run_partial"
	ChangedLinesUndetermined      CoverageNote = "changed_lines_undetermined"
	TestRunIncomplete             CoverageNote = "test_run_incomplete"
)

func notesOf(collected collectevidence.Result) []CoverageNote {
	var notes []CoverageNote
	if note, noted := coverageNote(collected.CoverageWarning, collected.NoCoverageData); noted {
		notes = append(notes, note)
	}
	if collected.NewCodeUnmeasured {
		notes = append(notes, ChangedLinesUndetermined)
	}
	if collected.Tests == collectevidence.TestsIncomplete {
		notes = append(notes, TestRunIncomplete)
	}
	return notes
}

func coverageNote(kind collectevidence.CoverageWarning, coverageMissing bool) (CoverageNote, bool) {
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
