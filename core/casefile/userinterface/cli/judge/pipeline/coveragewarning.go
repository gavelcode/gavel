package pipeline

import "github.com/usegavel/gavel/core/casefile/application/collectevidence"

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
