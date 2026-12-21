package collector_test

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	ingestfind "github.com/usegavel/gavel/core/casefile/application/ingestfindings"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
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
		SARIFFiles:      namedFiles(f.sarifFiles),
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

func namedFiles(docs map[string][][]byte) map[string][]runner.SARIFFile {
	if docs == nil {
		return nil
	}
	files := make(map[string][]runner.SARIFFile, len(docs))
	for name, list := range docs {
		for index, data := range list {
			files[name] = append(files[name], runner.SARIFFile{Name: fmt.Sprintf("%s/%d.sarif", name, index), Data: data})
		}
	}
	return files
}
