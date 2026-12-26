package judge

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

type recordedChangedLines struct{ asked []string }

func (recorded *recordedChangedLines) ChangedLines(_ context.Context, _, baseRef string) (map[string][]int, error) {
	recorded.asked = append(recorded.asked, baseRef)
	return map[string][]int{}, nil
}

type lcovOfNothing struct{}

func (lcovOfNothing) CollectCoverage(context.Context, string, []string, []string, collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	return collectevidence.CoverageResult{Data: []byte("SF:a.go\n"), Tests: collectevidence.TestsPassed}, nil
}

type noPerLine struct{}

func (noPerLine) ParsePerLine([]byte) (map[string]map[int]int, error) { return nil, nil }

type noSourceCode struct{}

func (noSourceCode) LanguageOf(string) string                   { return "" }
func (noSourceCode) PackageOf(_, _ string) (string, bool)       { return "", false }
func (noSourceCode) ExecutableLines(_, _ string, l []int) []int { return l }

func TestRun_ADelegatedRunFindsTheNewCodeAgainstTheDefaultBranchOfTheServer(t *testing.T) {
	server := &judgingServer{hasGate: true, branch: "trunk", judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	recorded := &recordedChangedLines{}
	seed := func(dependencies *deps) {
		dependencies.collectEvH = collectevidence.NewHandler(
			stubFindingsCollector{}, lcovOfNothing{}, nil,
			testFindingsHandler(), testCoverageHandler(), measurenewcode.NewHandler(noPerLine{}, noSourceCode{}),
			collectevidence.WithChangedLinesSource(recorded),
		)
	}

	_, err := runDelegatedSeeded(t, server, newProjectWithGate(t, "core", "//core/..."), seed, &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, []string{"trunk"}, recorded.asked)
}

func TestRun_ADelegatedRunFindsTheNewCodeAgainstTheDeclaredBranchWhenTheServerDoesNotKnowTheProject(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	recorded := &recordedChangedLines{}
	seed := func(dependencies *deps) {
		dependencies.collectEvH = collectevidence.NewHandler(
			stubFindingsCollector{}, lcovOfNothing{}, nil,
			testFindingsHandler(), testCoverageHandler(), measurenewcode.NewHandler(noPerLine{}, noSourceCode{}),
			collectevidence.WithChangedLinesSource(recorded),
		)
	}

	_, err := runDelegatedSeeded(t, server, newProjectWithGate(t, "core", "//core/..."), seed, &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, []string{"main"}, recorded.asked)
}

func TestRun_AnAbsoluteDelegatedRunFindsTheNewCodeAgainstTheDefaultBranchOfTheServer(t *testing.T) {
	server := &judgingServer{hasGate: true, branch: "trunk", judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	recorded := &recordedChangedLines{}
	seed := func(dependencies *deps) {
		dependencies.collectEvH = collectevidence.NewHandler(
			stubFindingsCollector{}, lcovOfNothing{}, nil,
			testFindingsHandler(), testCoverageHandler(), measurenewcode.NewHandler(noPerLine{}, noSourceCode{}),
			collectevidence.WithChangedLinesSource(recorded),
		)
	}

	_, err := runDelegatedSeeded(t, server, newProjectWithGate(t, "core", "//core/..."), seed, &bytes.Buffer{}, &bytes.Buffer{}, "--absolute")

	require.NoError(t, err)
	assert.Equal(t, []string{"trunk"}, recorded.asked)
}
