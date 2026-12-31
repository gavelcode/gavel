package collector

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	coresarif "github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcecode"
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

type archtestOf struct {
	language string
	aspect   catalog.Aspect
}

func archtestsOf(selection map[string][]string, deps catalog.Deps) []archtestOf {
	languages := make([]string, 0, len(selection))
	for language := range selection {
		languages = append(languages, language)
	}
	sort.Strings(languages)
	var archtests []archtestOf
	for _, language := range languages {
		for _, tool := range selection[language] {
			aspect, known := catalog.AspectFor(language, tool, deps)
			if known && catalog.IsArchtestAspect(aspect.Name) {
				archtests = append(archtests, archtestOf{language: language, aspect: aspect})
			}
		}
	}
	return archtests
}

func (c *BazelArchitectureCollector) CollectViolations(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) ([]evidencedto.Evidence, collectevidence.ArchitectureRun, error) {
	deps, err := moduledeps.Detect(workspace)
	if err != nil {
		return nil, collectevidence.ArchitectureRun{}, fmt.Errorf("select aspects: %w", err)
	}
	if _, err := catalog.SelectedAspects(selection, deps); err != nil {
		return nil, collectevidence.ArchitectureRun{}, fmt.Errorf("select aspects: %w", err)
	}
	archtests := archtestsOf(selection, deps)
	if len(archtests) == 0 {
		return nil, collectevidence.ArchitectureRun{}, nil
	}
	archAspects := make([]catalog.Aspect, 0, len(archtests))
	for _, archtest := range archtests {
		archAspects = append(archAspects, archtest.aspect)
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

	reported, err := inScope(workspace, targets, result.SARIFFiles)
	if err != nil {
		return nil, collectevidence.ArchitectureRun{}, err
	}

	run := collectevidence.ArchitectureRun{}
	if result.BuildWarning != nil {
		run.BuildWarning = result.BuildWarning.Error()
	}

	var evidences []evidencedto.Evidence
	for _, archtest := range archtests {
		source := "archtest (" + archtest.language + ")"
		files := reported[archtest.aspect.Name]
		if len(files) == 0 {
			run.Unreported = append(run.Unreported, source)
			continue
		}
		var violations []evidencedto.Violation
		seen := make(map[evidencedto.Violation]struct{})
		for _, file := range files {
			found, err := coresarif.ParseArchitectureViolations(file.Data)
			if err != nil {
				return nil, collectevidence.ArchitectureRun{}, fmt.Errorf("parse archtest SARIF: %w", err)
			}
			for _, violation := range found {
				if _, duplicate := seen[violation]; duplicate {
					continue
				}
				seen[violation] = struct{}{}
				violations = append(violations, violation)
			}
			run.SARIFDocs = append(run.SARIFDocs, file.Data)
			if pkg, owned := sourcecode.NewReader().PackageOf(workspace, file.Name); owned {
				if run.Packages == nil {
					run.Packages = make(map[string][]string)
				}
				run.Packages[source] = append(run.Packages[source], pkg)
			}
			dependencies, reported, err := coresarif.ParseLayerDependencies(file.Data)
			if err != nil {
				return nil, collectevidence.ArchitectureRun{}, fmt.Errorf("parse archtest SARIF: %w", err)
			}
			run.LayerDependencies = append(run.LayerDependencies, dependencies...)
			if !reported && !slices.Contains(run.WithoutLayerDependencies, source) {
				run.WithoutLayerDependencies = append(run.WithoutLayerDependencies, source)
			}
		}
		evidences = append(evidences, evidencedto.Evidence{
			Subtype:      "architecture",
			Source:       source,
			CollectedAt:  time.Now().UTC(),
			Architecture: &evidencedto.Architecture{Violations: violations},
		})
	}
	return evidences, run, nil
}
