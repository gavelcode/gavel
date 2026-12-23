package valueobjects

type CoverageGapReason string

const (
	CoverageTestsFailed CoverageGapReason = "tests failed during the coverage run"
	CoverageNoTests     CoverageGapReason = "no tests found"
	CoverageNoData      CoverageGapReason = "no coverage data"

	CoverageNewCodeUndetermined CoverageGapReason = "the lines changed since the default branch could not be determined; fetch that branch (fetch-depth: 0 in CI) or set default_branch in gavel.yaml"
)

type TestResult int

const (
	TestsPassed TestResult = iota + 1
	TestsFailed
	TestsIncomplete
)
