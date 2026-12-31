package circumstances

import (
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type Circumstances struct {
	reference    standing.Standing
	compared     bool
	tests        casefilevo.TestResult
	failedTests  []string
	coverageGap  casefilevo.CoverageGapReason
	newCodeGap   casefilevo.CoverageGapReason
	partial      bool
	withoutTests bool
	notLookedAt  []standing.Origin
}

func New() Circumstances { return Circumstances{} }

func (circumstances Circumstances) ComparedWith(reference standing.Standing) Circumstances {
	circumstances.reference = reference
	circumstances.compared = true
	return circumstances
}

func (circumstances Circumstances) WithTests(result casefilevo.TestResult) Circumstances {
	circumstances.tests = result
	return circumstances
}

func (circumstances Circumstances) WithFailedTests(names []string) Circumstances {
	circumstances.failedTests = append([]string(nil), names...)
	return circumstances
}

func (circumstances Circumstances) FailedTests() []string {
	return append([]string(nil), circumstances.failedTests...)
}

func (circumstances Circumstances) WithoutCoverage(reason casefilevo.CoverageGapReason) Circumstances {
	circumstances.coverageGap = reason
	return circumstances
}

func (circumstances Circumstances) WithoutNewCodeCoverage(reason casefilevo.CoverageGapReason) Circumstances {
	circumstances.newCodeGap = reason
	return circumstances
}

func (circumstances Circumstances) OverPartOfTheProject() Circumstances {
	circumstances.partial = true
	return circumstances
}

func (circumstances Circumstances) WithoutTests() Circumstances {
	circumstances.withoutTests = true
	return circumstances
}

func (circumstances Circumstances) NotLookingAt(places []standing.Origin) Circumstances {
	circumstances.notLookedAt = append([]standing.Origin(nil), places...)
	return circumstances
}

func (circumstances Circumstances) NotLookedAt() []standing.Origin {
	return append([]standing.Origin(nil), circumstances.notLookedAt...)
}

func (circumstances Circumstances) Excuses(subtype evidence.Subtype) bool {
	if circumstances.partial {
		return true
	}
	return circumstances.withoutTests && subtype.NeedsTests()
}

func (circumstances Circumstances) TestsWereLeftOut() bool { return circumstances.withoutTests }

func (circumstances Circumstances) PartOfTheProject() bool { return circumstances.partial }

func (circumstances Circumstances) WhatWasSeenMayBecomeTheBaseline() bool {
	return !circumstances.partial
}

func (circumstances Circumstances) CoverageMayBecomeTheBaseline() bool {
	if circumstances.coverageGap != "" || circumstances.withoutTests {
		return false
	}
	return circumstances.tests != casefilevo.TestsFailed && circumstances.tests != casefilevo.TestsIncomplete
}

func (circumstances Circumstances) Standing() (standing.Standing, bool) {
	return circumstances.reference, circumstances.compared
}

func (circumstances Circumstances) Tests() (casefilevo.TestResult, bool) {
	return circumstances.tests, circumstances.tests != 0
}

func (circumstances Circumstances) CoverageGap() (casefilevo.CoverageGapReason, bool) {
	return circumstances.coverageGap, circumstances.coverageGap != ""
}

func (circumstances Circumstances) NewCodeGap() (casefilevo.CoverageGapReason, bool) {
	return circumstances.newCodeGap, circumstances.newCodeGap != ""
}
