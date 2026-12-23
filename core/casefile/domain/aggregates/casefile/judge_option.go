package casefile

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects"

type JudgeOption func(*judgement)

type judgement struct {
	unmeasuredCoverage *valueobjects.CoverageGapReason
	unmeasuredNewCode  *valueobjects.CoverageGapReason
	testResult         *valueobjects.TestResult
}

func WithTestResult(result valueobjects.TestResult) JudgeOption {
	return func(j *judgement) { j.testResult = &result }
}

func WithUnmeasuredCoverage(reason valueobjects.CoverageGapReason) JudgeOption {
	return func(j *judgement) { j.unmeasuredCoverage = &reason }
}

func WithUnmeasuredNewCode(reason valueobjects.CoverageGapReason) JudgeOption {
	return func(j *judgement) { j.unmeasuredNewCode = &reason }
}
