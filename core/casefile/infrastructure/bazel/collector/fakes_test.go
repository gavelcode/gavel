package collector_test

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type fakeAnalysisRunner struct {
	sarifFiles   map[string][][]byte
	files        map[string][]runner.SARIFFile
	coverageData []byte
	buildWarning error
	coverageWarn error
	tests        runner.TestOutcome
	failedTests  []string
	err          error
	config       runner.AnalysisConfig
}

func (f *fakeAnalysisRunner) RunAnalysis(_ context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	f.config = config
	if f.err != nil {
		return nil, f.err
	}
	reported := namedFiles(f.sarifFiles)
	if f.files != nil {
		reported = f.files
	}
	return &runner.AnalysisResult{
		SARIFFiles:      reported,
		CoverageData:    f.coverageData,
		BuildWarning:    f.buildWarning,
		CoverageWarning: f.coverageWarn,
		Tests:           f.tests,
		FailedTests:     f.failedTests,
	}, nil
}

func namedFiles(docs map[string][][]byte) map[string][]runner.SARIFFile {
	if docs == nil {
		return nil
	}
	files := make(map[string][]runner.SARIFFile, len(docs))
	for name, list := range docs {
		for index, data := range list {
			files[name] = append(files[name], runner.SARIFFile{Name: fmt.Sprintf("pkg/%s.%d.sarif", name, index), Data: data})
		}
	}
	return files
}
