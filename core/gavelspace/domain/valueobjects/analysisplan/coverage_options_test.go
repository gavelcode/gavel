package analysisplan_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
)

func TestNewCoverageOptionsKeepsEveryOption(t *testing.T) {
	options, err := analysisplan.NewCoverageOptions("small,medium,-large", "-integration,-manual", "//backend/...")

	require.NoError(t, err)
	assert.Equal(t, "small,medium,-large", options.TestSizeFilters())
	assert.Equal(t, "-integration,-manual", options.TestTagFilters())
	assert.Equal(t, "//backend/...", options.InstrumentationFilter())
	assert.NotEqual(t, analysisplan.CoverageOptions{}, options)
}

func TestEmptyOptionsMeanTheDefault(t *testing.T) {
	options, err := analysisplan.NewCoverageOptions("", "", "")

	require.NoError(t, err)
	assert.Equal(t, analysisplan.CoverageOptions{}, options)
	assert.Empty(t, options.TestSizeFilters())
	assert.Empty(t, options.TestTagFilters())
	assert.Empty(t, options.InstrumentationFilter())
}

func TestNewCoverageOptionsAcceptsEveryTestSize(t *testing.T) {
	for _, sizes := range []string{"small", "medium", "large", "enormous", "-enormous", "small,-large", "enormous,large,medium,small"} {
		t.Run(sizes, func(t *testing.T) {
			options, err := analysisplan.NewCoverageOptions(sizes, "", "")

			require.NoError(t, err)
			assert.Equal(t, sizes, options.TestSizeFilters())
		})
	}
}

func TestNewCoverageOptionsRejectsATestSizeBazelDoesNotKnow(t *testing.T) {
	for _, sizes := range []string{"huge", "small,", ",small", "small,,medium", "--small", "-", "Small", "small medium", "small, medium", "small\\nmedium"} {
		t.Run(sizes, func(t *testing.T) {
			_, err := analysisplan.NewCoverageOptions(sizes, "", "")

			require.ErrorIs(t, err, analysisplan.ErrInvalidCoverageOptions)
			assert.Contains(t, err.Error(), "test_size_filters")
		})
	}
}

func TestNewCoverageOptionsRejectsWhitespaceInATagFilter(t *testing.T) {
	for _, tags := range []string{"a b", "a\tb", "a\nb", "a\r\nb", " a"} {
		_, err := analysisplan.NewCoverageOptions("", tags, "")

		require.ErrorIs(t, err, analysisplan.ErrInvalidCoverageOptions, "%q", tags)
		assert.Contains(t, err.Error(), "test_tag_filters")
	}
}

func TestNewCoverageOptionsRejectsWhitespaceInAnInstrumentationFilter(t *testing.T) {
	for _, filter := range []string{"//a/... //b/...", "//a\n", "\t//a"} {
		_, err := analysisplan.NewCoverageOptions("", "", filter)

		require.ErrorIs(t, err, analysisplan.ErrInvalidCoverageOptions, "%q", filter)
		assert.Contains(t, err.Error(), "instrumentation_filter")
	}
}

func TestNewPlanKeepsItsCoverageOptions(t *testing.T) {
	options, err := analysisplan.NewCoverageOptions("small,large", "-slow", "//core/...")
	require.NoError(t, err)

	plan, err := analysisplan.NewPlan(coreScope(t), nil, nil, options)

	require.NoError(t, err)
	assert.Equal(t, options, plan.CoverageOptions())
	assert.Equal(t, analysisplan.CoverageOptions{}, analysisplan.Plan{}.CoverageOptions())
}
