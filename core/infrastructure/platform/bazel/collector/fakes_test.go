package collector_test

import (
	"context"

	"github.com/usegavel/gavel/core/application/casefile/evidencedto"
	ingestfind "github.com/usegavel/gavel/core/application/casefile/ingestfindings"
	"github.com/usegavel/gavel/core/infrastructure/platform/bazel/runner"
)

type fakeAnalysisRunner struct {
	sarifFiles   map[string][][]byte
	coverageData []byte
	buildWarning error
	coverageWarn error
	tests        runner.TestOutcome
	err          error
	config       runner.AnalysisConfig
}

func (f *fakeAnalysisRunner) RunAnalysis(_ context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	f.config = config
	if f.err != nil {
		return nil, f.err
	}
	return &runner.AnalysisResult{
		SARIFFiles:      f.sarifFiles,
		CoverageData:    f.coverageData,
		BuildWarning:    f.buildWarning,
		CoverageWarning: f.coverageWarn,
		Tests:           f.tests,
	}, nil
}

type fakeFindingsParser struct {
	returnEmpty bool
	err         error
}

func (f *fakeFindingsParser) Execute(_ context.Context, _ ingestfind.Command) (ingestfind.Result, error) {
	if f.err != nil {
		return ingestfind.Result{}, f.err
	}
	return ingestfind.Result{Evidence: evidencedto.Evidence{Subtype: "code_quality"}}, nil
}
