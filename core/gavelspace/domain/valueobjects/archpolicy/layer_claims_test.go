package archpolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
)

func layerOf(t *testing.T, patterns ...string) archpolicy.Layer {
	t.Helper()
	layer, err := archpolicy.NewLayer("layer", patterns)
	require.NoError(t, err)
	return layer
}

func TestLayerClaims(t *testing.T) {
	tests := []struct {
		name     string
		folder   string
		patterns []string
		want     bool
	}{
		{"exactDirectoryMatchWithRecursiveSuffix", "internal/domain", []string{"internal/domain/..."}, true},
		{"recursiveMatchForNestedFolder", "internal/domain/order", []string{"internal/domain/..."}, true},
		{"noMatchForUnrelatedPath", "internal/other", []string{"internal/domain/...", "internal/application/..."}, false},
		{"doubleWildcardMatchesMultipleSegments", "src/main/java/com/example/domain", []string{"src/main/java/**/domain/..."}, true},
		{"doubleWildcardWithDeeperNesting", "src/main/java/com/example/deep/domain/model", []string{"src/main/java/**/domain/..."}, true},
		{"prefixOverlapWithoutSeparatorDoesNotMatch", "internal/domain_extra", []string{"internal/domain/..."}, false},
		{"exactPatternWithoutRecursiveSuffix", "internal/domain", []string{"internal/domain"}, true},
		{"exactPatternDoesNotMatchSubpath", "internal/domain/sub", []string{"internal/domain"}, false},
		{"doubleWildcardNoMatch", "src/main/java/com/example/service", []string{"src/main/java/**/domain/..."}, false},
		{"wildcardPatternExactSegmentMatch", "src/domain", []string{"src/**/domain"}, true},
		{"wildcardPatternExhaustsPathBeforePattern", "src", []string{"src/**/domain/model"}, false},
		{"wildcardPatternWithTrailingRecursiveSuffix", "src/main/java/domain/deep/nested", []string{"src/**/domain/..."}, true},
		{"patternExhaustedBeforePath", "internal/domain/sub/pkg", []string{"internal/domain"}, false},
		{"wildcardThenRecursiveSuffixAfterPathExhausted", "src/main/domain", []string{"src/**/domain/..."}, true},
		{"anyPatternOfTheLayerIsEnough", "core/casefile/domain", []string{"x/...", "core/**/domain/..."}, true},
		{"noPatternNoMatch", "core/casefile/application", []string{"x/...", "core/**/domain/..."}, false},
		{"theRootFolderIsNotClaimedByASubfolderPattern", ".", []string{"internal/domain/..."}, false},
		{"modulePrefixedJavaFolderIsClaimedByItsPackage", "svc/src/main/java/com/acme/domain/model", []string{"**/com/acme/domain/..."}, true},
		{"modulePrefixedJavaFolderIsClaimedByAPatternWritingTheRoot", "svc/src/main/java/com/acme/domain", []string{"src/main/java/**/domain/..."}, true},
		{"aJavaPatternWithModulePrefixClaimsTheFolderOfAnotherModuleByPackage", "other/src/main/java/com/acme/domain", []string{"svc/src/main/java/com/acme/domain/..."}, true},
		{"testSourceRootCountsToo", "svc/src/test/java/com/acme/domain", []string{"com/acme/domain/..."}, true},
		{"theEarliestRootWins", "a/src/main/java/b/src/test/java/domain", []string{"b/src/test/java/domain"}, false},
		{"theEarliestRootWinsAndItsPackageIsWhatFollows", "a/src/main/java/src/test/java/domain", []string{"m/src/main/java/src/test/java/domain"}, true},
		{"aFolderWithoutJavaRootIsOnlyComparedAsWritten", "internal/domain", []string{"src/main/java/**/domain/..."}, false},
		{"aLookalikeRootIsNotARoot", "xsrc/main/java/com/acme", []string{"com/acme/..."}, false},
		{"aPackagePatternClaimsTheSameFolderWithoutARoot", "com/acme", []string{"com/acme/..."}, true},
		{"packagePatternDoesNotClaimAPackageOfAnotherName", "svc/src/main/java/org/acme", []string{"com/acme/..."}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, layerOf(t, tt.patterns...).Claims(tt.folder))
		})
	}
}
