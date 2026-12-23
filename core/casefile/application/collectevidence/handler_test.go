package collectevidence_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

type fakeFindingsCollector struct {
	evidences       []evidencedto.Evidence
	rawFiles        []collectevidence.RawFile
	buildWarning    string
	unanalyzedTools []string
	err             error
}

func (f *fakeFindingsCollector) CollectFindings(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) ([]evidencedto.Evidence, []collectevidence.RawFile, string, []string, error) {
	return f.evidences, f.rawFiles, f.buildWarning, f.unanalyzedTools, f.err
}

type fakeCoverageCollector struct {
	data    []byte
	warning collectevidence.CoverageWarning
	tests   collectevidence.TestOutcome
	err     error
	calls   int
}

func (f *fakeCoverageCollector) CollectCoverage(_ context.Context, _ string, _ []string, _ []string, _ []string) (collectevidence.CoverageResult, error) {
	f.calls++
	return collectevidence.CoverageResult{Data: f.data, Warning: f.warning, Tests: f.tests}, f.err
}

type fakeArchCollector struct {
	evidence     *evidencedto.Evidence
	docs         [][]byte
	buildWarning string
	err          error
}

func (f *fakeArchCollector) CollectViolations(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) (*evidencedto.Evidence, collectevidence.ArchitectureRun, error) {
	return f.evidence, collectevidence.ArchitectureRun{SARIFDocs: f.docs, BuildWarning: f.buildWarning}, f.err
}

type fakeChangedLinesSource struct {
	lines map[string][]int
	err   error
}

func (f *fakeChangedLinesSource) ChangedLines(_ context.Context, _, _ string) (map[string][]int, error) {
	return f.lines, f.err
}

type capturingFindingsCollector struct {
	capturedTargets      []string
	capturedBazelConfigs []string
	evidences            []evidencedto.Evidence
	rawFiles             []collectevidence.RawFile
}

func (c *capturingFindingsCollector) CollectFindings(_ context.Context, _ string, targets []string, _ map[string][]string, bazelConfigs []string) ([]evidencedto.Evidence, []collectevidence.RawFile, string, []string, error) {
	c.capturedTargets = targets
	c.capturedBazelConfigs = bazelConfigs
	return c.evidences, c.rawFiles, "", nil, nil
}

func newHandlerWith(findings *fakeFindingsCollector, opts ...collectevidence.HandlerOption) *collectevidence.Handler {
	lcovParser := lcov.NewParser()
	return collectevidence.NewHandler(
		findings, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
		opts...,
	)
}

func newHandler(findings *fakeFindingsCollector, coverage *fakeCoverageCollector, arch *fakeArchCollector) *collectevidence.Handler {
	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	findingsHandler := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser})
	coverageHandler := parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser})
	nccHandler := measurenewcode.NewHandler(lcovParser)

	return collectevidence.NewHandler(
		findings, coverage, arch,
		findingsHandler, coverageHandler,
		nccHandler,
	)
}

func TestExecute_FindingsOnly_QuickMode(t *testing.T) {
	findings := &fakeFindingsCollector{
		evidences: []evidencedto.Evidence{
			{Subtype: "code_quality", Findings: []evidencedto.Finding{{RuleID: "r1", FingerprintID: "fp1"}}},
		},
		rawFiles: []collectevidence.RawFile{{Format: "sarif", Source: "test.sarif"}},
	}

	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 1, result.FindingsCount)
	assert.Len(t, result.Fingerprints, 1)
	assert.Equal(t, "fp1", result.Fingerprints[0])
}

func TestExecute_QuickModeCollectsArchitectureButNotCoverage(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
			},
		},
	}
	coverage := &fakeCoverageCollector{}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{evidence: archEv, docs: [][]byte{[]byte("{}")}})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 1, result.ViolationsCount)
	assert.Len(t, result.Violations, 1)
	assert.Len(t, result.ArchIDs, 1)
	assert.Equal(t, 0, coverage.calls, "quick mode must not collect coverage")
	assert.False(t, result.NoCoverageData)
}

func TestExecute_PropagatesBuildWarning(t *testing.T) {
	findings := &fakeFindingsCollector{
		evidences:    []evidencedto.Evidence{{Subtype: "code_quality"}},
		buildWarning: "bazel build had failures",
	}

	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, "bazel build had failures", result.BuildWarning)
}

func TestExecute_PropagatesUnanalyzedTools(t *testing.T) {
	findings := &fakeFindingsCollector{
		evidences:       []evidencedto.Evidence{{Subtype: "code_quality"}},
		unanalyzedTools: []string{"typescript_eslint_submission_aspect"},
	}

	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"typescript_eslint_submission_aspect"}, result.UnanalyzedTools)
}

func TestExecute_NoBuildWarning_WhenCleanBuild(t *testing.T) {
	findings := &fakeFindingsCollector{
		evidences: []evidencedto.Evidence{{Subtype: "code_quality"}},
	}

	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, result.BuildWarning)
}

func TestExecute_WithCoverage(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")
	findings := &fakeFindingsCollector{}
	coverage := &fakeCoverageCollector{data: lcovData}

	handler := newHandler(findings, coverage, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.InDelta(t, 66.6, result.CovPercent, 1.0)
}

func TestExecute_WithArchitecture(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
			},
		},
	}

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: archEv, docs: [][]byte{[]byte("{}")}})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 1, result.ViolationsCount)
	assert.Len(t, result.ArchIDs, 1)
}

func TestExecute_WithArchitectureFiltersToNewViolations(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "web", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "ui", TargetPkg: "infra", Message: "forbidden"},
			},
		},
	}

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: archEv, docs: [][]byte{[]byte("{}")}})

	baselineArchIDs := []string{"layer:api:domain", "layer:web:domain"}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, baselineArchIDs)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 1, result.ViolationsCount, "only new violations counted")
	assert.Equal(t, 1, result.ArchDelta.NewCount)
	assert.Equal(t, 2, result.ArchDelta.ExistingCount)
	assert.Equal(t, 0, result.ArchDelta.FixedCount)
}

func TestExecute_ArchIDsCarryAllCurrentViolationsForRatchet(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "web", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "ui", TargetPkg: "infra", Message: "forbidden"},
			},
		},
	}

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: archEv, docs: [][]byte{[]byte("{}")}})

	baselineArchIDs := []string{"layer:api:domain", "layer:web:domain"}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, baselineArchIDs)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"layer:api:domain", "layer:web:domain", "layer:ui:infra"}, result.ArchIDs)
}

func emptyArchEvidence() *evidencedto.Evidence {
	return &evidencedto.Evidence{Subtype: "architecture", Architecture: &evidencedto.Architecture{}}
}

func TestExecute_EvaluatedArchitectureWithoutViolationsYieldsAnEmptyKnownList(t *testing.T) {
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: emptyArchEvidence()})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.NotNil(t, result.ArchIDs)
	assert.Empty(t, result.ArchIDs)
	require.NotNil(t, result.ArchEvidence)
	assert.Empty(t, result.ArchEvidence.Architecture.Violations)
}

func TestExecute_FixingEveryKnownViolationCountsAsFixed(t *testing.T) {
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: emptyArchEvidence()})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, []string{"layer:api:domain", "layer:web:domain"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 2, result.ArchDelta.FixedCount)
	assert.Equal(t, 0, result.ArchDelta.NewCount)
	assert.Equal(t, 0, result.ViolationsCount)
}

func TestExecute_ArchitectureThatWasNotEvaluatedYieldsNoListAndNoEvidence(t *testing.T) {
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, []string{"layer:api:domain"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Nil(t, result.ArchIDs)
	assert.Nil(t, result.ArchEvidence)
	assert.Equal(t, 0, result.ArchDelta.FixedCount)
}

func TestExecute_ArchEvidenceKeepsTheKnownViolationsThatTheCaseFileEvidenceDrops(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "ui", TargetPkg: "infra", Message: "forbidden"},
			},
		},
	}
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: archEv})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, []string{"layer:api:domain"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Len(t, result.Violations, 1, "the case file evidence carries only the new violations")
	require.NotNil(t, result.ArchEvidence)
	assert.Len(t, result.ArchEvidence.Architecture.Violations, 2)
}

func TestExecute_WithArchitectureNoBaselineReportsAllNew(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "web", TargetPkg: "domain", Message: "forbidden"},
			},
		},
	}

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: archEv, docs: [][]byte{[]byte("{}")}})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 2, result.ViolationsCount, "all violations are new when no baseline")
	assert.Equal(t, 2, result.ArchDelta.NewCount)
	assert.Equal(t, 0, result.ArchDelta.ExistingCount)
}

func TestExecute_WithScopedTargets_PassesToCollectors(t *testing.T) {
	capturing := &capturingFindingsCollector{}

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		capturing, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
	)

	scoped := []string{"//core/domain:model", "//core/application:app"}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil,
		collectevidence.WithScopedTargets(scoped),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, scoped, capturing.capturedTargets)
}

func TestExecute_WithBazelConfigs_PassesToCollectors(t *testing.T) {
	capturing := &capturingFindingsCollector{}

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		capturing, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil,
		collectevidence.WithBazelConfigs([]string{"remote", "ci"}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"remote", "ci"}, capturing.capturedBazelConfigs)
}

func TestExecute_WithChangedLinesSource_InvokesNCC(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")
	cls := &fakeChangedLinesSource{
		lines: map[string][]int{"main.go": {1, 2, 3}},
	}

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: lcovData}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
		collectevidence.WithChangedLinesSource(cls),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Greater(t, result.NCCPercent, 0.0)
}

func TestExecute_WithPerLineParser_PopulatesCoverageByFile(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: lcovData}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
		collectevidence.WithPerLineParser(lcovParser),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, result.CoverageByFile, 1)
	assert.Equal(t, "main.go", result.CoverageByFile[0].FilePath)
	assert.Equal(t, []int{1, 2}, result.CoverageByFile[0].Covered)
	assert.Equal(t, []int{3}, result.CoverageByFile[0].Uncovered)
}

func TestExecute_NoPerLineParser_EmptyCoverageByFile(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{data: lcovData}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, result.CoverageByFile)
}

func TestExecute_NilChangedLinesSource_SkipsNCC(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{data: lcovData}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 0.0, result.NCCPercent)
}

func TestExecute_FindingsError(t *testing.T) {
	findings := &fakeFindingsCollector{err: errors.New("build failed")}
	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "findings")
}

func TestExecute_CoverageCollectorError(t *testing.T) {
	coverage := &fakeCoverageCollector{err: errors.New("coverage failed")}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "coverage")
}

func TestExecute_ArchitectureCollectorError(t *testing.T) {
	arch := &fakeArchCollector{err: errors.New("arch failed")}
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, arch)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "architecture")
}

func TestExecute_NilFindingsCollector(t *testing.T) {
	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		nil, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, 0, result.FindingsCount)
}

func TestExecute_NilCoverageCollector(t *testing.T) {
	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, nil, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, 0.0, result.CovPercent)
}

func TestExecute_NilArchCollector(t *testing.T) {
	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{}, nil,
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, 0, result.ViolationsCount)
}

func TestExecute_CoverageByFileParserError(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	failParser := &fakePerLineParser{err: errors.New("parse failed")}
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: lcovData}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
		collectevidence.WithPerLineParser(failParser),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "coverage by file")
}

func TestExecute_AbsoluteArchReturnsAll(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "web", TargetPkg: "domain", Message: "forbidden"},
			},
		},
	}

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: archEv})

	baselineArchIDs := []string{"layer:api:domain"}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, true, baselineArchIDs)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, 2, result.ViolationsCount, "absolute mode counts all violations")
}

func TestExecute_CoverageEmptyData(t *testing.T) {
	coverage := &fakeCoverageCollector{data: []byte{}}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "coverage")
}

func TestExecute_CoverageParseError(t *testing.T) {
	malformedLCOV := []byte("TN:\nSF:main.go\nLF:notanumber\nend_of_record\n")
	coverage := &fakeCoverageCollector{data: malformedLCOV}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "coverage")
}

type fakePerLineParser struct {
	err error
}

func (f *fakePerLineParser) ParsePerLine(_ []byte) (map[string]map[int]int, error) {
	return nil, f.err
}

func executeFull(t *testing.T, coverage *fakeCoverageCollector, quick bool) collectevidence.Result {
	t.Helper()
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, quick, false, nil)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecute_CarriesTheCoverageWarningOut(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{warning: collectevidence.CoverageWarningTestsFailed}, false)

	assert.Equal(t, collectevidence.CoverageWarningTestsFailed, result.CoverageWarning)
	assert.True(t, result.NoCoverageData)
}

func TestExecute_CarriesTheCoverageWarningWhenCoverageWasStillCollected(t *testing.T) {
	lcov := []byte("TN:\nSF:main.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")

	result := executeFull(t, &fakeCoverageCollector{data: lcov, warning: collectevidence.CoverageWarningPartial}, false)

	assert.Equal(t, collectevidence.CoverageWarningPartial, result.CoverageWarning)
	assert.False(t, result.NoCoverageData)
}

func TestExecute_NoCoverageDataIsNotSetWhenCoverageIsSkipped(t *testing.T) {
	assert.False(t, executeFull(t, &fakeCoverageCollector{}, true).NoCoverageData)
}

func TestExecute_NoCoverageDataWhenTheRunProducedNone(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{}, false)

	assert.True(t, result.NoCoverageData)
	assert.Equal(t, collectevidence.CoverageWarningNone, result.CoverageWarning)
}

func TestResult_UnmeasuredCoverageNamesTheReason(t *testing.T) {
	cases := map[collectevidence.CoverageWarning]valueobjects.CoverageGapReason{
		collectevidence.CoverageWarningTestsFailed: valueobjects.CoverageTestsFailed,
		collectevidence.CoverageWarningNoTests:     valueobjects.CoverageNoTests,
		collectevidence.CoverageWarningPartial:     valueobjects.CoverageNoData,
		collectevidence.CoverageWarningNone:        valueobjects.CoverageNoData,
	}
	for warning, want := range cases {
		got, unmeasured := collectevidence.Result{NoCoverageData: true, CoverageWarning: warning}.UnmeasuredCoverage()

		assert.True(t, unmeasured)
		assert.Equal(t, want, got)
	}
}

func TestResult_MeasuredOrSkippedCoverageIsNotUnmeasured(t *testing.T) {
	_, unmeasured := collectevidence.Result{CoverageWarning: collectevidence.CoverageWarningTestsFailed}.UnmeasuredCoverage()

	assert.False(t, unmeasured)
}

func TestExecute_CarriesTheTestOutcomeOfTheCoverageRun(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{tests: collectevidence.TestsFailed}, false)

	got, known := result.TestResult()

	assert.True(t, known)
	assert.Equal(t, valueobjects.TestsFailed, got)
}

func TestExecute_CarriesAnIncompleteTestRun(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{tests: collectevidence.TestsIncomplete}, false)

	got, known := result.TestResult()

	assert.True(t, known)
	assert.Equal(t, valueobjects.TestsIncomplete, got)
}

func TestResult_TestResultIsUnknownWhenNoTestsRan(t *testing.T) {
	_, known := collectevidence.Result{}.TestResult()

	assert.False(t, known)
}

const nccLCOV = "TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n"

type failingPerLineParser struct{}

func (failingPerLineParser) ParsePerLine([]byte) (map[string]map[int]int, error) {
	return nil, errors.New("boom")
}

func executeWithChangedLines(t *testing.T, cls *fakeChangedLinesSource) (collectevidence.Result, error) {
	t.Helper()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: []byte(nccLCOV)}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}),
		measurenewcode.NewHandler(lcovParser),
		collectevidence.WithChangedLinesSource(cls),
	)
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	if err != nil {
		return collectevidence.Result{}, fmt.Errorf("execute: %w", err)
	}
	return result, nil
}

func TestExecute_RecordsThatNewCodeWasNotMeasuredWhenChangedLinesFail(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{err: errors.New("no base")})

	require.NoError(t, err)
	reason, unmeasured := result.UnmeasuredNewCode()
	assert.True(t, unmeasured)
	assert.Equal(t, valueobjects.CoverageNewCodeUndetermined, reason)
	assert.Zero(t, result.NCCPercent)
}

func TestExecute_NewCodeIsMeasuredWhenChangedLinesAreKnown(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{lines: map[string][]int{"main.go": {1, 2, 3}}})

	require.NoError(t, err)
	_, unmeasured := result.UnmeasuredNewCode()
	assert.False(t, unmeasured)
}

func TestExecute_NoChangedLinesIsNotAnUnmeasuredNewCode(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{lines: map[string][]int{}})

	require.NoError(t, err)
	_, unmeasured := result.UnmeasuredNewCode()
	assert.False(t, unmeasured)
}

func newCodeEvidenceOf(result collectevidence.Result) *evidencedto.NewCodeCoverage {
	for _, evidence := range result.Evidences {
		if evidence.NewCodeCoverage != nil {
			return evidence.NewCodeCoverage
		}
	}
	return nil
}

func TestExecute_NoChangedLinesYieldsNewCodeCoverageEvidenceWithNothingCoverable(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{lines: map[string][]int{}})

	require.NoError(t, err)
	measured := newCodeEvidenceOf(result)
	require.NotNil(t, measured)
	assert.Zero(t, measured.CoverableLines)
	assert.Zero(t, measured.CoveredLines)
}

func TestExecute_UnknownChangedLinesYieldNoNewCodeCoverageEvidence(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{err: errors.New("no base")})

	require.NoError(t, err)
	assert.Nil(t, newCodeEvidenceOf(result))
}

func TestExecute_ReturnsTheErrorOfTheNewCodeCoverageIngestion(t *testing.T) {
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: []byte(nccLCOV)}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcov.NewParser()}),
		measurenewcode.NewHandler(failingPerLineParser{}),
		collectevidence.WithChangedLinesSource(&fakeChangedLinesSource{lines: map[string][]int{"main.go": {1}}}),
	)
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false, false, nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "new code coverage")
}

func TestExecute_QuickRunDoesNotLookForChangedLines(t *testing.T) {
	handler := newHandlerWith(&fakeFindingsCollector{}, collectevidence.WithChangedLinesSource(&fakeChangedLinesSource{err: errors.New("no base")}))
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	_, unmeasured := result.UnmeasuredNewCode()
	assert.False(t, unmeasured)
}

const failedBuildReason = "some targets failed to build, so they were not analyzed"

func executeCatalogRun(t *testing.T, findings *fakeFindingsCollector, arch *fakeArchCollector) collectevidence.Result {
	t.Helper()
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true, false, nil)
	require.NoError(t, err)
	result, err := newHandler(findings, &fakeCoverageCollector{}, arch).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecute_AFailedBuildOfTheFindingsRunIsAHardToolFailure(t *testing.T) {
	result := executeCatalogRun(t, &fakeFindingsCollector{buildWarning: "bazel build had failures"}, &fakeArchCollector{})

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	assert.Equal(t, []evidencedto.ToolFailure{{Tool: "bazel", Reason: failedBuildReason, Degraded: false, Provenance: "catalog"}}, failures)
	assert.Equal(t, "bazel build had failures", result.BuildWarning)
}

func TestExecute_AFailedBuildOfTheArchitectureRunIsAHardToolFailure(t *testing.T) {
	result := executeCatalogRun(t, &fakeFindingsCollector{}, &fakeArchCollector{buildWarning: "bazel build had failures"})

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	require.Len(t, failures, 1)
	assert.Equal(t, "bazel", failures[0].Tool)
	assert.Equal(t, failedBuildReason, failures[0].Reason)
	assert.False(t, failures[0].Degraded)
	assert.Equal(t, "bazel build had failures", result.BuildWarning)
}

func TestExecute_ABuildFailureReportedByBothRunsIsRecordedOnce(t *testing.T) {
	result := executeCatalogRun(t, &fakeFindingsCollector{buildWarning: "failed"}, &fakeArchCollector{buildWarning: "failed"})

	assert.Len(t, evidencedto.ExtractToolFailures(result.Evidences), 1)
}

func TestExecute_ACleanBuildRecordsNoToolFailure(t *testing.T) {
	result := executeCatalogRun(t, &fakeFindingsCollector{}, &fakeArchCollector{})

	assert.Empty(t, evidencedto.ExtractToolFailures(result.Evidences))
}
