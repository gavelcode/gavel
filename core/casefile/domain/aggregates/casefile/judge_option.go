package casefile

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
)

type JudgeOption func(*judgement)

type judgement struct {
	unmeasuredCoverage *valueobjects.CoverageGapReason
	unmeasuredNewCode  *valueobjects.CoverageGapReason
	testResult         *valueobjects.TestResult
	violationTracking  *tracking.IdentifierResult
	requiredEvidence   map[evidence.Subtype]struct{}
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

func WithViolationTracking(result tracking.IdentifierResult) JudgeOption {
	return func(j *judgement) { j.violationTracking = &result }
}

func WithRequiredEvidence(subtypes ...evidence.Subtype) JudgeOption {
	return func(j *judgement) {
		if j.requiredEvidence == nil {
			j.requiredEvidence = make(map[evidence.Subtype]struct{}, len(subtypes))
		}
		for _, subtype := range subtypes {
			j.requiredEvidence[subtype] = struct{}{}
		}
	}
}
