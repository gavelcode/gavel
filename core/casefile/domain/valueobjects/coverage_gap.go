package valueobjects

type CoverageGapReason string

const (
	CoverageTestsFailed CoverageGapReason = "tests failed during the coverage run"
	CoverageNoTests     CoverageGapReason = "no tests found"
	CoverageNoData      CoverageGapReason = "no coverage data"
)

type TestResult int

const (
	TestsPassed TestResult = iota + 1
	TestsFailed
	TestsIncomplete
)
