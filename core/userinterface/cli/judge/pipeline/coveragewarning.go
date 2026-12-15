package pipeline

import "github.com/usegavel/gavel/core/application/casefile/collectevidence"

func coverageWarningMessage(kind collectevidence.CoverageWarning) string {
	switch kind {
	case collectevidence.CoverageWarningTestsFailed:
		return "tests failed during the coverage run — coverage is incomplete or missing"
	case collectevidence.CoverageWarningNoTests:
		return "no tests found for coverage"
	case collectevidence.CoverageWarningPartial:
		return "the coverage run had partial failures — coverage may be incomplete"
	case collectevidence.CoverageWarningNone:
	}
	return ""
}
