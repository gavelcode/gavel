package archpolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
)

type layerSpec struct {
	name     string
	patterns []string
}

type ruleSpec struct {
	source string
	deny   []string
}

func policyOf(t *testing.T, layers []layerSpec, rules ...ruleSpec) archpolicy.Policy {
	t.Helper()
	built := make([]archpolicy.Layer, 0, len(layers))
	for _, spec := range layers {
		layer, err := archpolicy.NewLayer(spec.name, spec.patterns)
		require.NoError(t, err)
		built = append(built, layer)
	}
	denies := make([]archpolicy.DenyRule, 0, len(rules))
	for _, spec := range rules {
		rule, err := archpolicy.NewDenyRule(spec.source+"-denies", spec.source, spec.deny)
		require.NoError(t, err)
		denies = append(denies, rule)
	}
	policy, err := archpolicy.NewPolicy(built, denies, false)
	require.NoError(t, err)
	return policy
}

func folders(values ...string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
	}
}

func TestAppliedTo_EveryLayerClaimingAFolderIsApplied(t *testing.T) {
	policy := policyOf(t,
		[]layerSpec{{"domain", []string{"internal/domain/..."}}, {"application", []string{"internal/application/..."}}},
		ruleSpec{"domain", []string{"application"}})

	applied, err := policy.AppliedTo(folders("apps/cli", "internal/domain/order", "internal/application"))

	require.NoError(t, err)
	assert.Empty(t, applied.LibraryLayers())
	assert.Len(t, applied.Layers(), 2)
}

func TestAppliedTo_ALayerThatMatchesNoFolderIsAnErrorThatNamesIt(t *testing.T) {
	policy := policyOf(t,
		[]layerSpec{{"domain", []string{"internal/domian/..."}}, {"application", []string{"internal/application/..."}}},
		ruleSpec{"domain", []string{"application"}})

	_, err := policy.AppliedTo(folders("internal/domain", "internal/application"))

	require.ErrorIs(t, err, archpolicy.ErrLayerWithoutFolder)
	assert.EqualError(t, err, "layers that match no folder of the repository: domain (internal/domian/...)")
}

func TestAppliedTo_TheErrorNamesEveryLayerAtFaultSortedByName(t *testing.T) {
	policy := policyOf(t,
		[]layerSpec{
			{"infrastructure", []string{"a/...", "b/..."}},
			{"domain", []string{"internal/domian/..."}},
			{"application", []string{"internal/application/..."}},
		},
		ruleSpec{"domain", []string{"application", "infrastructure"}},
		ruleSpec{"infrastructure", []string{"domain"}})

	_, err := policy.AppliedTo(folders("internal/application"))

	require.ErrorIs(t, err, archpolicy.ErrLayerWithoutFolder)
	assert.EqualError(t, err, "layers that match no folder of the repository: domain (internal/domian/...), infrastructure (a/..., b/...)")
}

func TestAppliedTo_APolicyWithoutFoldersRejectsEveryLayer(t *testing.T) {
	policy := policyOf(t, []layerSpec{{"domain", []string{"internal/domain/..."}}})

	_, err := policy.AppliedTo(folders())

	require.ErrorIs(t, err, archpolicy.ErrLayerWithoutFolder)
}

func TestAppliedTo_AppliedPolicyIsANewOneAndTheOriginalStaysUntouched(t *testing.T) {
	policy := policyOf(t,
		[]layerSpec{{"domain", []string{"internal/domain/..."}}, {"sql", []string{"database/sql/..."}}},
		ruleSpec{"domain", []string{"sql"}})

	applied, err := policy.AppliedTo(folders("internal/domain"))

	require.NoError(t, err)
	assert.Equal(t, []string{"sql"}, applied.LibraryLayers())
	assert.Empty(t, policy.LibraryLayers())
}

func TestAppliedTo_LibraryLayers(t *testing.T) {
	tests := []struct {
		name    string
		layers  []layerSpec
		rules   []ruleSpec
		folders []string
		want    []string
		failing []string
	}{
		{
			name:    "aDeniedLayerThatPointsOutsideTheRepositoryIsALibrary",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"sql", []string{"database/sql/..."}}},
			rules:   []ruleSpec{{"domain", []string{"sql"}}},
			folders: []string{"internal/domain"},
			want:    []string{"sql"},
		},
		{
			name:    "aGoModulePathPointsOutside",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"pq", []string{"github.com/lib/pq/..."}}},
			rules:   []ruleSpec{{"domain", []string{"pq"}}},
			folders: []string{"internal/domain"},
			want:    []string{"pq"},
		},
		{
			name:    "aJavaPackageOutsideTheRepositoryIsALibrary",
			layers:  []layerSpec{{"domain", []string{"src/main/java/**/domain/..."}}, {"spring", []string{"org/springframework/..."}}},
			rules:   []ruleSpec{{"domain", []string{"spring"}}},
			folders: []string{"svc/src/main/java/com/acme/domain"},
			want:    []string{"spring"},
		},
		{
			name:    "aJavaPackageThatTheRepositoryHasIsNotALibrary",
			layers:  []layerSpec{{"domain", []string{"src/main/java/**/domain/..."}}, {"acme", []string{"com/acme/web/..."}}},
			rules:   []ruleSpec{{"domain", []string{"acme"}}},
			folders: []string{"svc/src/main/java/com/acme/domain"},
			failing: []string{"acme"},
		},
		{
			name:    "aLayerThatARuleUsesAsSourceIsNeverALibrary",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"sql", []string{"database/sql/..."}}},
			rules:   []ruleSpec{{"domain", []string{"sql"}}, {"sql", []string{"domain"}}},
			folders: []string{"internal/domain"},
			failing: []string{"sql"},
		},
		{
			name:    "aLayerNoRuleDeniesIsNeverALibrary",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"sql", []string{"database/sql/..."}}},
			folders: []string{"internal/domain"},
			failing: []string{"sql"},
		},
		{
			name:    "aPatternWhoseFirstFolderExistsInTheRepositoryIsNotALibrary",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"typo", []string{"internal/domian/..."}}},
			rules:   []ruleSpec{{"domain", []string{"typo"}}},
			folders: []string{"internal/domain"},
			failing: []string{"typo"},
		},
		{
			name:    "aPatternThatStartsWithADoubleWildcardPointsInside",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"typo", []string{"**/domian/..."}}},
			rules:   []ruleSpec{{"domain", []string{"typo"}}},
			folders: []string{"internal/domain"},
			failing: []string{"typo"},
		},
		{
			name:    "aPatternWritingAJavaRootPointsInside",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"typo", []string{"src/main/java/com/acme/domian/..."}}},
			rules:   []ruleSpec{{"domain", []string{"typo"}}},
			folders: []string{"internal/domain"},
			failing: []string{"typo"},
		},
		{
			name:    "aLayerWithOnePatternInsideAndOneOutsideIsNotALibrary",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"mixed", []string{"database/sql/...", "internal/domian/..."}}},
			rules:   []ruleSpec{{"domain", []string{"mixed"}}},
			folders: []string{"internal/domain"},
			failing: []string{"mixed"},
		},
		{
			name:    "aLibraryThatTheRepositoryClaimsIsNotMarkedAsLibrary",
			layers:  []layerSpec{{"domain", []string{"internal/domain/..."}}, {"vendored", []string{"third_party/lib/..."}}},
			rules:   []ruleSpec{{"domain", []string{"vendored"}}},
			folders: []string{"internal/domain", "third_party/lib/x"},
		},
		{
			name:    "twoSegmentsOfAJavaPatternAgainstThePackageOfAFolder",
			layers:  []layerSpec{{"domain", []string{"src/main/java/**/domain/..."}}, {"typo", []string{"com/acme/web/..."}}},
			rules:   []ruleSpec{{"domain", []string{"typo"}}},
			folders: []string{"svc/src/main/java/com/acme/domain", "svc/src/main/java/org/other/x"},
			failing: []string{"typo"},
		},
	}

	for _, scenario := range tests {
		t.Run(scenario.name, func(t *testing.T) {
			policy := policyOf(t, scenario.layers, scenario.rules...)

			applied, err := policy.AppliedTo(folders(scenario.folders...))

			if len(scenario.failing) > 0 {
				require.ErrorIs(t, err, archpolicy.ErrLayerWithoutFolder)
				for _, name := range scenario.failing {
					assert.Contains(t, err.Error(), name+" (")
				}
				return
			}
			require.NoError(t, err)
			if len(scenario.want) == 0 {
				assert.Empty(t, applied.LibraryLayers())
				return
			}
			assert.Equal(t, scenario.want, applied.LibraryLayers())
		})
	}
}

func TestAppliedTo_LibraryLayersAreSortedByName(t *testing.T) {
	policy := policyOf(t,
		[]layerSpec{{"domain", []string{"internal/domain/..."}}, {"zlib", []string{"z/..."}}, {"alib", []string{"a/..."}}},
		ruleSpec{"domain", []string{"zlib", "alib"}})

	applied, err := policy.AppliedTo(folders("internal/domain"))

	require.NoError(t, err)
	assert.Equal(t, []string{"alib", "zlib"}, applied.LibraryLayers())
}

func TestAppliedTo_StopsReadingFoldersOnceEveryLayerClaimedOne(t *testing.T) {
	policy := policyOf(t, []layerSpec{{"domain", []string{"internal/domain/..."}}})
	read := 0
	source := func(yield func(string) bool) {
		for _, folder := range []string{"internal/domain", "never/read", "never/read/either"} {
			read++
			if !yield(folder) {
				return
			}
		}
	}

	_, err := policy.AppliedTo(source)

	require.NoError(t, err)
	assert.Equal(t, 1, read)
}

func TestLibraryLayersIsEmptyBeforeAppliedTo(t *testing.T) {
	policy := policyOf(t, []layerSpec{{"domain", []string{"internal/domain/..."}}})

	assert.Empty(t, policy.LibraryLayers())
}
