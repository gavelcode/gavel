package collector

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	coresarif "github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type BazelArchitectureCollector struct {
	runner AnalysisRunner
}

func NewBazelArchitectureCollector(r AnalysisRunner) *BazelArchitectureCollector {
	return &BazelArchitectureCollector{runner: r}
}

func (c *BazelArchitectureCollector) CollectViolations(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) (*evidencedto.Evidence, collectevidence.ArchitectureRun, error) {
	selected, err := catalog.SelectedAspects(selection, moduledeps.Detect(workspace))
	if err != nil {
		return nil, collectevidence.ArchitectureRun{}, fmt.Errorf("select aspects: %w", err)
	}
	archAspects := make([]catalog.Aspect, 0, len(selected))
	for _, aspect := range selected {
		if catalog.IsArchtestAspect(aspect.Name) {
			archAspects = append(archAspects, aspect)
		}
	}
	if len(archAspects) == 0 {
		return nil, collectevidence.ArchitectureRun{}, nil
	}

	config := runner.AnalysisConfig{
		Workspace:    workspace,
		Targets:      targets,
		Aspects:      archAspects,
		BazelConfigs: bazelConfigs,
	}

	result, err := c.runner.RunAnalysis(ctx, config)
	if err != nil {
		return nil, collectevidence.ArchitectureRun{}, fmt.Errorf("run archtest: %w", err)
	}

	var buildWarning string
	if result.BuildWarning != nil {
		buildWarning = result.BuildWarning.Error()
	}

	var allViolations []evidencedto.Violation
	seen := make(map[evidencedto.Violation]struct{})
	var sarifDocs [][]byte
	for _, asp := range archAspects {
		files, ok := result.SARIFFiles[asp.Name]
		if !ok {
			continue
		}
		for _, file := range files {
			violations, err := coresarif.ParseArchitectureViolations(file.Data)
			if err != nil {
				return nil, collectevidence.ArchitectureRun{}, fmt.Errorf("parse archtest SARIF: %w", err)
			}
			for _, violation := range violations {
				if _, duplicate := seen[violation]; duplicate {
					continue
				}
				seen[violation] = struct{}{}
				allViolations = append(allViolations, violation)
			}
			sarifDocs = append(sarifDocs, file.Data)
		}
	}

	run := collectevidence.ArchitectureRun{SARIFDocs: sarifDocs, BuildWarning: buildWarning}
	if len(sarifDocs) == 0 {
		return nil, run, nil
	}

	evidence := evidencedto.Evidence{
		Subtype:      "architecture",
		Source:       "archtest",
		CollectedAt:  time.Now().UTC(),
		Architecture: &evidencedto.Architecture{Violations: allViolations},
	}
	return &evidence, run, nil
}
