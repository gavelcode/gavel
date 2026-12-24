package valueobjects

type CoverageGapReason string

const (
	CoverageTestsFailed CoverageGapReason = "tests failed during the coverage run"
	CoverageNoTests     CoverageGapReason = "no tests found"
	CoverageNoData      CoverageGapReason = "no coverage data"

	CoverageNewCodeUndetermined CoverageGapReason = "the lines changed since the default branch could not be determined"
)

type TestResult int

const (
	TestsPassed TestResult = iota + 1
	TestsFailed
	TestsIncomplete
)
