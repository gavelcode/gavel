package judgeworkspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
)

func lookedAt(extra ...func(*judgeworkspace.ProjectResult)) judgeworkspace.ProjectResult {
	result := judgeworkspace.ProjectResult{
		Name:          "core",
		ReportedTools: []string{"golangci-lint"},
		Newness:       judgeworkspace.Newness{Findings: judgeworkspace.Compared, Violations: judgeworkspace.Compared},
	}
	for _, change := range extra {
		change(&result)
	}
	return result
}

func texts(notes []judgeworkspace.Note) []string {
	out := make([]string, 0, len(notes))
	for _, note := range notes {
		out = append(out, note.Text())
	}
	return out
}

func codes(notes []judgeworkspace.Note) []judgeworkspace.NoteCode {
	out := make([]judgeworkspace.NoteCode, 0, len(notes))
	for _, note := range notes {
		out = append(out, note.Code())
	}
	return out
}

func TestARunWithNothingToWarnAboutHasNoNotes(t *testing.T) {
	assert.Empty(t, lookedAt().Notes())
}

func TestNobodyLookingIsANoteThatSaysTheProjectOrTheFile(t *testing.T) {
	whole := judgeworkspace.ProjectResult{Name: "core", Newness: judgeworkspace.Newness{Findings: judgeworkspace.Compared, Violations: judgeworkspace.Compared}}
	file := judgeworkspace.ProjectResult{Name: "core", TargetFile: "docs/a.md", Newness: whole.Newness}

	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteNobodyLooked}, codes(whole.Notes()))
	assert.Equal(t, []string{"No analyzer looked for findings in core: 0 findings does not mean that the code is clean."}, texts(whole.Notes()))
	assert.Equal(t, []string{"No analyzer of core looks at docs/a.md: no finding is not a clean file."}, texts(file.Notes()))
}

func TestEachToolFailureIsANoteWithItsReasonAndTheBridgeMark(t *testing.T) {
	result := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.ToolFailures = []evidencedto.ToolFailure{
			{Tool: "golangci-lint", Reason: "boom", Provenance: "catalog"},
			{Tool: "revive", Reason: "timed out", Degraded: true, Provenance: "catalog"},
			{Tool: "shellcheck", Reason: "no SARIF produced", Provenance: "bridge"},
		}
	})

	notes := result.Notes()

	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteToolFailed, judgeworkspace.NoteToolIncomplete, judgeworkspace.NoteToolFailed}, codes(notes))
	assert.Equal(t, []string{
		"Analysis incomplete — golangci-lint did not report: boom; this is not a pass, and an absence of findings does not mean the code is clean.",
		"Analysis incomplete — revive analysed only part of the project: timed out; this is not a pass, and an absence of findings does not mean the code is clean.",
		"Analysis incomplete — shellcheck [bridge — not guaranteed by gavel] did not report: no SARIF produced; this is not a pass, and an absence of findings does not mean the code is clean.",
	}, texts(notes))
}

func TestABuildWithFailuresIsANoteWithItsReason(t *testing.T) {
	result := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.BuildWarning = "bazel build had failures (partial results collected): exit status 1\nmore output"
	})

	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteBuildFailed}, codes(result.Notes()))
	assert.Equal(t, []string{"The bazel build had failures, so results may be incomplete and the verdict is unreliable: bazel build had failures (partial results collected): exit status 1."}, texts(result.Notes()))
}

func TestWhenTheBuildFailedNoNoteSaysThatNobodyLooksOrThatThereAreNoTargets(t *testing.T) {
	for name, targetFile := range map[string]string{"a project": "", "a file": "core/broken.go"} {
		t.Run(name, func(t *testing.T) {
			result := judgeworkspace.ProjectResult{
				Name:            "core",
				TargetFile:      targetFile,
				BuildWarning:    "the build failed for //core:lib: core/broken.go:3:14: syntax error: unexpected {, expected )",
				UnanalyzedTools: []string{"golangci-lint"},
				Newness:         judgeworkspace.Newness{Findings: judgeworkspace.Compared, Violations: judgeworkspace.Compared},
			}

			notes := result.Notes()

			assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteBuildFailed}, codes(notes))
			assert.Contains(t, notes[0].Text(), "//core:lib")
			assert.Contains(t, notes[0].Text(), "core/broken.go:3:14: syntax error")
		})
	}
}

func TestAToolThatAnalysedNothingIsANoteUnlessItFailedAlready(t *testing.T) {
	result := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.UnanalyzedTools = []string{"pmd", "spotbugs", "revive"}
		result.ToolFailures = []evidencedto.ToolFailure{{Tool: "revive", Reason: "no targets"}}
	})

	notes := result.Notes()

	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteToolFailed, judgeworkspace.NoteToolAnalysedNothing}, codes(notes))
	assert.Equal(t, "Project core enables pmd, spotbugs, but no analyzable targets were found: those tools produced zero findings and are not covered by this verdict.", notes[1].Text())
}

func TestFindingsWithoutABaselineAreANoteAndArchitectureWithoutOneOnlyWhenTheRunHasArchitecture(t *testing.T) {
	without := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.Newness = judgeworkspace.Newness{Findings: judgeworkspace.NoBaseline, Violations: judgeworkspace.NoBaseline}
	})
	with := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.Newness = without.Newness
		result.ArchitectureCollected = true
	})

	assert.Equal(t, []string{"No baseline to compare with: every finding counts as new."}, texts(without.Notes()))
	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteNoBaselineForFindings, judgeworkspace.NoteNoBaselineForArchitecture}, codes(with.Notes()))
	assert.Equal(t, "No baseline of the architecture to compare with: every violation counts as new.", with.Notes()[1].Text())
}

func TestAnAbsoluteRunIsANoteAndNotAMissingBaseline(t *testing.T) {
	result := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.Newness = judgeworkspace.Newness{Findings: judgeworkspace.AbsoluteRun, Violations: judgeworkspace.AbsoluteRun}
		result.ArchitectureCollected = true
	})

	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteAbsoluteRun}, codes(result.Notes()))
	assert.Equal(t, []string{"Not compared: absolute run, so nothing counts as new or accepted."}, texts(result.Notes()))
}

func TestCoverageThatWasNotMeasuredSaysWhyWithTheRealReason(t *testing.T) {
	cases := map[string]struct {
		change func(*judgeworkspace.ProjectResult)
		want   string
	}{
		"the reason of the run": {func(result *judgeworkspace.ProjectResult) {
			result.NoCoverageData = true
			result.CoverageNotes = []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageRunPartial, Reason: "//pkg:lib did not build\nsecond line"}}
		}, "Coverage was not measured: the coverage run had partial failures, so coverage may be incomplete: //pkg:lib did not build."},
		"the tests that failed": {func(result *judgeworkspace.ProjectResult) {
			result.NoCoverageData = true
			result.Rulings = []finalize.RulingView{{Subtype: "tests", Passed: false, Detail: "2 tests failed"}}
		}, "Coverage was not measured: 2 tests failed."},
		"the ruling that already says it": {func(result *judgeworkspace.ProjectResult) {
			result.NoCoverageData = true
			result.Rulings = []finalize.RulingView{{Subtype: "coverage", Passed: false, Detail: "coverage was not measured: no coverage data"}}
		}, "Coverage was not measured: no coverage data."},
		"a report with no line to count": {func(result *judgeworkspace.ProjectResult) {
			result.NoCoverageData = true
			result.CoverageNotes = []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageNothingToCount}}
		}, "Coverage was not measured: the coverage report had no line to count."},
		"no data at all": {func(result *judgeworkspace.ProjectResult) {
			result.NoCoverageData = true
		}, "Coverage was not measured: the run produced no coverage data."},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			notes := lookedAt(each.change).Notes()

			require.Len(t, notes, 1)
			assert.Equal(t, judgeworkspace.NoteCoverageNotMeasured, notes[0].Code())
			assert.Equal(t, each.want, notes[0].Text())
		})
	}
}

func TestACoverageThatWasLeftOutOnPurposeIsNotANote(t *testing.T) {
	assert.Empty(t, lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.CoverageSkipped = true
		result.NoCoverageData = true
	}).Notes())
}

func TestCoverageMeasuredButIncompleteSaysWhyAndTheChangedLinesAreTheirOwnNote(t *testing.T) {
	result := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.CoverageNotes = []judgeworkspace.CoverageNote{
			{Kind: judgeworkspace.CoverageIncompleteTestsFailed, Reason: "//a:test failed"},
			{Kind: judgeworkspace.TestRunIncomplete, Reason: "interrupted"},
			{Kind: judgeworkspace.ChangedLinesBranchMissing},
		}
	})

	notes := result.Notes()

	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteCoverageIncomplete, judgeworkspace.NoteCoverageIncomplete, judgeworkspace.NoteChangedLinesUnknown}, codes(notes))
	assert.Equal(t, []string{
		"Coverage is incomplete — some tests failed: //a:test failed.",
		"The test run did not complete, so coverage may be incomplete: interrupted.",
		"The lines changed since the default branch could not be determined: fetch that branch (fetch-depth: 0 in CI) or set default_branch in gavel.yaml.",
	}, texts(notes))
}

func TestTheChangedLinesNoteGivesTheReasonGitOrTheDiskGave(t *testing.T) {
	result := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.CoverageNotes = []judgeworkspace.CoverageNote{
			{Kind: judgeworkspace.ChangedLinesUndetermined, Reason: "git show-ref: fatal: detected dubious ownership in repository at '/ws'"},
		}
	})

	assert.Equal(t, []string{
		"The lines changed since the default branch could not be determined: git show-ref: fatal: detected dubious ownership in repository at '/ws'.",
	}, texts(result.Notes()))
}

func TestTheNotesComeInTheOrderOfWhatStopsOneFromTrustingTheVerdict(t *testing.T) {
	result := judgeworkspace.ProjectResult{
		Name:                  "core",
		ArchitectureCollected: true,
		Newness:               judgeworkspace.Newness{Findings: judgeworkspace.NoBaseline, Violations: judgeworkspace.NoBaseline},
		UnanalyzedTools:       []string{"pmd"},
		NoCoverageData:        true,
		ToolFailures:          []evidencedto.ToolFailure{{Tool: "revive", Reason: "boom"}},
		CoverageNotes:         []judgeworkspace.CoverageNote{{Kind: judgeworkspace.ChangedLinesBranchMissing}},
	}

	assert.Equal(t, []judgeworkspace.NoteCode{
		judgeworkspace.NoteNobodyLooked,
		judgeworkspace.NoteToolFailed,
		judgeworkspace.NoteToolAnalysedNothing,
		judgeworkspace.NoteCoverageNotMeasured,
		judgeworkspace.NoteChangedLinesUnknown,
		judgeworkspace.NoteNoBaselineForFindings,
		judgeworkspace.NoteNoBaselineForArchitecture,
	}, codes(result.Notes()))
}

func TestAStoredVerdictCarriesTheNotes(t *testing.T) {
	result := judgeworkspace.ProjectResult{Name: "core", Newness: judgeworkspace.Newness{Findings: judgeworkspace.NoBaseline}, ReportedTools: []string{"revive"}}

	assert.Equal(t, []storedverdicts.Note{{Code: "no_baseline", Text: "No baseline to compare with: every finding counts as new."}}, result.Stored().Notes)
}

func TestARunThatCollectedArchitectureEvidenceHasArchitecture(t *testing.T) {
	with := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{Evidences: []evidencedto.Evidence{{Subtype: "architecture", Architecture: &evidencedto.Architecture{}}}}, "web", judgeworkspace.Options{})
	without := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{}, "web", judgeworkspace.Options{})

	assert.True(t, with.ArchitectureCollected)
	assert.False(t, without.ArchitectureCollected)
}

func TestTheReasonOfTheCoverageIsSaidOnceWhenTheTestRunDidNotComplete(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{Tests: collectevidence.TestsIncomplete, CoverageReason: "interrupted"}, "web", judgeworkspace.Options{})

	assert.Equal(t, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.TestRunIncomplete, Reason: "interrupted"}}, got.CoverageNotes)
}

func TestARunOverOneFileDoesNotSayThatTheOtherToolsHadNoTargets(t *testing.T) {
	whole := lookedAt(func(result *judgeworkspace.ProjectResult) { result.UnanalyzedTools = []string{"eslint"} })
	file := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.UnanalyzedTools = []string{"eslint"}
		result.TargetFile = "core/a.go"
	})

	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteToolAnalysedNothing}, codes(whole.Notes()))
	assert.Empty(t, file.Notes())
}

func TestAStoredVerdictSaysWhetherTheRunWasComparedWithTheBaseline(t *testing.T) {
	cases := map[string]struct {
		findings judgeworkspace.Comparison
		want     bool
	}{
		"compared":    {judgeworkspace.Compared, true},
		"no baseline": {judgeworkspace.NoBaseline, false},
		"absolute":    {judgeworkspace.AbsoluteRun, false},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			result := judgeworkspace.ProjectResult{Name: "core", Newness: judgeworkspace.Newness{Findings: each.findings}}

			assert.Equal(t, each.want, result.Stored().Compared)
		})
	}
}

func TestTheChangedLinesNoteNamesTheBranchThatWasLookedForAndWhereToChangeIt(t *testing.T) {
	cases := map[string]struct {
		note judgeworkspace.CoverageNote
		set  func(*judgeworkspace.ProjectResult)
		want string
	}{
		"local": {
			note: judgeworkspace.CoverageNote{Kind: judgeworkspace.ChangedLinesBranchMissing},
			set:  func(result *judgeworkspace.ProjectResult) { result.ComparedBranch = "main" },
			want: "The lines changed since the default branch (main) could not be determined: fetch that branch (fetch-depth: 0 in CI) or set default_branch in gavel.yaml.",
		},
		"with a server": {
			note: judgeworkspace.CoverageNote{Kind: judgeworkspace.ChangedLinesBranchMissing},
			set: func(result *judgeworkspace.ProjectResult) {
				result.ComparedBranch = "trunk"
				result.ServerProjectKey = "core"
			},
			want: "The lines changed since the default branch (trunk) could not be determined: fetch that branch (fetch-depth: 0 in CI) or change it on the server, which follows it and not gavel.yaml: PUT /api/v1/projects/core/default-branch.",
		},
		"the branch is there and git failed": {
			note: judgeworkspace.CoverageNote{Kind: judgeworkspace.ChangedLinesUndetermined, Reason: "no common history"},
			set: func(result *judgeworkspace.ProjectResult) {
				result.ComparedBranch = "develop"
				result.ServerProjectKey = "core"
			},
			want: "The lines changed since the default branch (develop) could not be determined: no common history.",
		},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			result := lookedAt(func(result *judgeworkspace.ProjectResult) {
				result.CoverageNotes = []judgeworkspace.CoverageNote{each.note}
				each.set(result)
			})

			assert.Equal(t, []string{each.want}, texts(result.Notes()))
		})
	}
}

func TestTheTextOfTheNoteOfARunNoGateJudgedNamesTheProjectAndSaysPassSaysNothing(t *testing.T) {
	assert.Equal(t, "No quality gate is set for core: nothing was demanded, so PASS says nothing of its quality, and no new finding is accepted.", judgeworkspace.NoQualityGateText("core"))
}

func TestWhatNobodyLookedAtIsANoteWithHowManyPlacesAndOneOfThem(t *testing.T) {
	one := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.NotLookedAt = []finalize.NotLookedAt{{Source: "golangci-lint", Place: "pkg/skipped.go"}}
	})
	two := lookedAt(func(result *judgeworkspace.ProjectResult) {
		result.NotLookedAt = []finalize.NotLookedAt{{Source: "golangci-lint", Place: "pkg/skipped.go"}, {Source: "archtest (go)", Place: "arch/domain/b"}}
	})

	assert.Equal(t, []judgeworkspace.NoteCode{judgeworkspace.NoteAcceptedNotLookedAt}, codes(one.Notes()))
	assert.Equal(t, []string{"This run did not look at 1 place with accepted findings or violations, for example pkg/skipped.go: what is accepted there stays in the baseline and is not counted as fixed."}, texts(one.Notes()))
	assert.Equal(t, []string{"This run did not look at 2 places with accepted findings or violations, for example pkg/skipped.go: what is accepted there stays in the baseline and is not counted as fixed."}, texts(two.Notes()))
}

func TestARunThatLookedAtEverythingAcceptedHasNoNoteAboutIt(t *testing.T) {
	assert.NotContains(t, codes(lookedAt().Notes()), judgeworkspace.NoteAcceptedNotLookedAt)
	assert.Contains(t, judgeworkspace.AllNoteCodes(), judgeworkspace.NoteAcceptedNotLookedAt)
}

func TestARunOfACheckoutWithoutABranchSaysSoInOneNote(t *testing.T) {
	here := lookedAt(func(r *judgeworkspace.ProjectResult) { r.MissingBranch = judgeworkspace.BranchMissingJudgedHere }).Notes()
	sent := lookedAt(func(r *judgeworkspace.ProjectResult) { r.MissingBranch = judgeworkspace.BranchMissingSent }).Notes()
	filed := lookedAt(func(r *judgeworkspace.ProjectResult) {
		r.MissingBranch = judgeworkspace.BranchMissingSentWithPullRequest
	}).Notes()
	withBranch := lookedAt().Notes()

	assert.Contains(t, codes(here), judgeworkspace.NoteNoBranch)
	assert.Contains(t, texts(here), "The checkout has no branch, so the result does not say which branch it is of: pass --branch.")
	assert.Contains(t, texts(sent), "The checkout has no branch, so the run counts for neither the state nor the baseline of a branch: pass --branch.")
	assert.Contains(t, texts(filed), "The checkout has no branch, so the run counts for the pull request but not for the state nor the baseline of a branch: pass --branch.")
	assert.NotContains(t, codes(withBranch), judgeworkspace.NoteNoBranch)
}
