package render

import (
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

var coverageNoteTexts = map[judgeworkspace.CoverageNoteKind]string{
	judgeworkspace.CoverageIncompleteTestsFailed: "coverage is incomplete — some tests failed",
	judgeworkspace.CoverageNoTests:               "no tests found for coverage",
	judgeworkspace.CoverageRunPartial:            "the coverage run had partial failures — coverage may be incomplete",
	judgeworkspace.CoverageNothingToCount:        "the coverage report had no line to count, so coverage was not measured",
	judgeworkspace.ChangedLinesUndetermined:      "the lines changed since the default branch could not be determined: fetch that branch (fetch-depth: 0 in CI) or set default_branch in gavel.yaml",
	judgeworkspace.TestRunIncomplete:             "the test run did not complete; the reason is above",
}

func CoverageNotes(notes []judgeworkspace.CoverageNote) string {
	texts := make([]string, 0, len(notes))
	for _, note := range notes {
		text := coverageNoteTexts[note.Kind]
		if reason := firstLine(note.Reason); reason != "" {
			text += ": " + reason
		}
		texts = append(texts, text)
	}
	return strings.Join(texts, "; ")
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(line)
}
