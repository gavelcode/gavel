package model

type CoverageGapReason string

const (
	CoverageTestsFailed CoverageGapReason = "tests failed during the coverage run"
	CoverageNoTests     CoverageGapReason = "no tests found"
	CoverageNoData      CoverageGapReason = "no coverage data"
)

type JudgeOption func(*judgement)

type TestResult int

const (
	TestsPassed TestResult = iota + 1
	TestsFailed
	TestsIncomplete
)

type judgement struct {
	unmeasuredCoverage *CoverageGapReason
	testResult         *TestResult
}

func WithTestResult(result TestResult) JudgeOption {
	return func(j *judgement) { j.testResult = &result }
}

func WithUnmeasuredCoverage(reason CoverageGapReason) JudgeOption {
	return func(j *judgement) { j.unmeasuredCoverage = &reason }
}
