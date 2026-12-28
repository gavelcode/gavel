package collector

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcecode"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func inScope(workspace string, targets []string, reported map[string][]runner.SARIFFile) (map[string][]runner.SARIFFile, error) {
	scope, err := targetscope.OfTargets(targets)
	if err != nil {
		return nil, fmt.Errorf("read the scope to collect: %w", err)
	}
	owner := func(file string) (string, bool) { return sourcecode.NewReader().PackageOf(workspace, file) }
	kept := make(map[string][]runner.SARIFFile, len(reported))
	for aspect, files := range reported {
		for _, file := range files {
			if scope.HasFile(file.Name, owner) {
				kept[aspect] = append(kept[aspect], file)
			}
		}
	}
	return kept, nil
}
