package gavelconfig_test

import (
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
)

func excludesOf(plan analysisplan.Plan) []string {
	scoped := plan.Scope().Excludes()
	excludes := make([]string, 0, len(scoped))
	for _, exclude := range scoped {
		excludes = append(excludes, exclude.String())
	}
	return excludes
}
