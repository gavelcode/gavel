package circumstances

import (
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type Circumstances struct {
	reference   standing.Standing
	compared    bool
	tests       casefilevo.TestResult
	coverageGap casefilevo.CoverageGapReason
	newCodeGap  casefilevo.CoverageGapReason
	partial     bool
	atHand      bool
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

func (circumstances Circumstances) OnTheEvidenceAtHand() Circumstances {
	circumstances.atHand = true
	return circumstances
}

func (circumstances Circumstances) OnlyOnTheEvidenceAtHand() bool { return circumstances.atHand }

func (circumstances Circumstances) PartOfTheProject() bool { return circumstances.partial }

func (circumstances Circumstances) WhatWasSeenMayBecomeTheBaseline() bool {
	return !circumstances.partial
}

func (circumstances Circumstances) CoverageMayBecomeTheBaseline() bool {
	if circumstances.coverageGap != "" || circumstances.atHand {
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
