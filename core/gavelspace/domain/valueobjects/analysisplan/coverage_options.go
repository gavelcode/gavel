package analysisplan

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

var testSizes = []string{"small", "medium", "large", "enormous"}

type CoverageOptions struct {
	testSizeFilters       string
	testTagFilters        string
	instrumentationFilter string
}

func NewCoverageOptions(testSizeFilters, testTagFilters, instrumentationFilter string) (CoverageOptions, error) {
	if err := validateTestSizeFilters(testSizeFilters); err != nil {
		return CoverageOptions{}, err
	}
	if strings.IndexFunc(testTagFilters, unicode.IsSpace) >= 0 {
		return CoverageOptions{}, fmt.Errorf("%w: test_tag_filters %q must not contain spaces or line breaks", ErrInvalidCoverageOptions, testTagFilters)
	}
	if strings.IndexFunc(instrumentationFilter, unicode.IsSpace) >= 0 {
		return CoverageOptions{}, fmt.Errorf("%w: instrumentation_filter %q must not contain spaces or line breaks", ErrInvalidCoverageOptions, instrumentationFilter)
	}
	return CoverageOptions{
		testSizeFilters:       testSizeFilters,
		testTagFilters:        testTagFilters,
		instrumentationFilter: instrumentationFilter,
	}, nil
}

func validateTestSizeFilters(filters string) error {
	if filters == "" {
		return nil
	}
	for _, entry := range strings.Split(filters, ",") {
		if !slices.Contains(testSizes, strings.TrimPrefix(entry, "-")) {
			return fmt.Errorf("%w: test_size_filters entry %q must be one of %s, optionally with a leading '-'", ErrInvalidCoverageOptions, entry, strings.Join(testSizes, ", "))
		}
	}
	return nil
}

func (options CoverageOptions) TestSizeFilters() string       { return options.testSizeFilters }
func (options CoverageOptions) TestTagFilters() string        { return options.testTagFilters }
func (options CoverageOptions) InstrumentationFilter() string { return options.instrumentationFilter }

func (options CoverageOptions) IsDefault() bool { return options == CoverageOptions{} }
