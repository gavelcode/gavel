package render_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/render"
)

func TestCoverageNotes_EachNoteHasItsSentence(t *testing.T) {
	cases := map[judgeworkspace.CoverageNoteKind]string{
		judgeworkspace.CoverageIncompleteTestsFailed: "coverage is incomplete — some tests failed",
		judgeworkspace.CoverageNoTests:               "no tests found for coverage",
		judgeworkspace.CoverageRunPartial:            "the coverage run had partial failures — coverage may be incomplete",
		judgeworkspace.ChangedLinesUndetermined:      "the lines changed since the default branch could not be determined: fetch that branch (fetch-depth: 0 in CI) or set default_branch in gavel.yaml",
		judgeworkspace.TestRunIncomplete:             "the test run did not complete; the reason is above",
	}
	for note, want := range cases {
		assert.Equal(t, want, render.CoverageNotes([]judgeworkspace.CoverageNote{{Kind: note}}), string(note))
	}
}

func TestCoverageNotes_AreJoinedInTheOrderTheyCame(t *testing.T) {
	got := render.CoverageNotes([]judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageRunPartial}, {Kind: judgeworkspace.TestRunIncomplete}})

	assert.Equal(t, "the coverage run had partial failures — coverage may be incomplete; the test run did not complete; the reason is above", got)
}

func TestCoverageNotes_NoNotesNoText(t *testing.T) {
	assert.Empty(t, render.CoverageNotes(nil))
}

func TestCoverageNotes_TheReasonFollowsTheSentenceInOneLine(t *testing.T) {
	got := render.CoverageNotes([]judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageRunPartial, Reason: "  //pkg:lib did not build  \nERROR: the whole output of bazel\nmore"}})

	assert.Equal(t, "the coverage run had partial failures — coverage may be incomplete: //pkg:lib did not build", got)
}
