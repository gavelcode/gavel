package model

type CoverageGapReason string

const (
	CoverageTestsFailed CoverageGapReason = "tests failed during the coverage run"
	CoverageNoTests     CoverageGapReason = "no tests found"
	CoverageNoData      CoverageGapReason = "no coverage data"
)

type JudgeOption func(*judgement)

type judgement struct {
	unmeasuredCoverage *CoverageGapReason
}

func WithUnmeasuredCoverage(reason CoverageGapReason) JudgeOption {
	return func(j *judgement) { j.unmeasuredCoverage = &reason }
}
