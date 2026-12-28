package render

import (
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

var coverageNoteTexts = map[judgeworkspace.CoverageNote]string{
	judgeworkspace.CoverageIncompleteTestsFailed: "coverage is incomplete — some tests failed",
	judgeworkspace.CoverageNoTests:               "no tests found for coverage",
	judgeworkspace.CoverageRunPartial:            "the coverage run had partial failures — coverage may be incomplete",
	judgeworkspace.ChangedLinesUndetermined:      "the lines changed since the default branch could not be determined: fetch that branch (fetch-depth: 0 in CI) or set default_branch in gavel.yaml",
	judgeworkspace.TestRunIncomplete:             "the test run did not complete; the reason is above",
}

func CoverageNotes(notes []judgeworkspace.CoverageNote) string {
	texts := make([]string, 0, len(notes))
	for _, note := range notes {
		texts = append(texts, coverageNoteTexts[note])
	}
	return strings.Join(texts, "; ")
}
