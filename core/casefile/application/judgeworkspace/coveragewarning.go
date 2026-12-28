package judgeworkspace

import (
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
)

const (
	changedLinesAdvice = "the lines changed since the default branch could not be determined: fetch that branch (fetch-depth: 0 in CI) or set default_branch in gavel.yaml"
	testRunAdvice      = "the test run did not complete; the reason is above"
)

func warningsOf(collected collectevidence.Result) string {
	var messages []string
	if message := coverageWarningMessage(collected.CoverageWarning, collected.NoCoverageData); message != "" {
		messages = append(messages, message)
	}
	if collected.NewCodeUnmeasured {
		messages = append(messages, changedLinesAdvice)
	}
	if collected.Tests == collectevidence.TestsIncomplete {
		messages = append(messages, testRunAdvice)
	}
	return strings.Join(messages, "; ")
}

func coverageWarningMessage(kind collectevidence.CoverageWarning, coverageMissing bool) string {
	switch kind {
	case collectevidence.CoverageWarningTestsFailed:
		if coverageMissing {
			return ""
		}
		return "coverage is incomplete — some tests failed"
	case collectevidence.CoverageWarningNoTests:
		return "no tests found for coverage"
	case collectevidence.CoverageWarningPartial:
		return "the coverage run had partial failures — coverage may be incomplete"
	case collectevidence.CoverageWarningNone:
	}
	return ""
}
