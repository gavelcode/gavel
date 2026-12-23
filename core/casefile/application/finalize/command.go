package finalize

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
)

type Reported struct {
	Tests       string
	CoverageGap string
	NewCodeGap  bool
}

type Command struct {
	tenantID     string
	caseFileID   string
	circumstance circumstances.Circumstances
}

func NewCommand(tenantID, caseFileID string, reported Reported) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(caseFileID) == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	circumstance, err := circumstancesOf(reported)
	if err != nil {
		return Command{}, err
	}
	cmd := Command{tenantID: tenantID, caseFileID: caseFileID, circumstance: circumstance}
	return cmd, nil
}

func circumstancesOf(reported Reported) (circumstances.Circumstances, error) {
	circumstance := circumstances.New()
	switch reported.Tests {
	case "passed":
		circumstance = circumstance.WithTests(casefilevo.TestsPassed)
	case "failed":
		circumstance = circumstance.WithTests(casefilevo.TestsFailed)
	case "incomplete":
		circumstance = circumstance.WithTests(casefilevo.TestsIncomplete)
	case "not_run":
	default:
		return circumstances.Circumstances{}, fmt.Errorf("%w: tests must be one of passed, failed, incomplete, not_run, got %q", ErrInvalidCommand, reported.Tests)
	}
	switch reported.CoverageGap {
	case "":
	case "tests_failed":
		circumstance = circumstance.WithoutCoverage(casefilevo.CoverageTestsFailed)
	case "no_tests":
		circumstance = circumstance.WithoutCoverage(casefilevo.CoverageNoTests)
	case "no_data":
		circumstance = circumstance.WithoutCoverage(casefilevo.CoverageNoData)
	default:
		return circumstances.Circumstances{}, fmt.Errorf("%w: coverage_gap must be one of tests_failed, no_tests, no_data, got %q", ErrInvalidCommand, reported.CoverageGap)
	}
	if reported.NewCodeGap {
		circumstance = circumstance.WithoutNewCodeCoverage(casefilevo.CoverageNewCodeUndetermined)
	}
	return circumstance, nil
}

func (c Command) TenantID() string   { return c.tenantID }
func (c Command) CaseFileID() string { return c.caseFileID }

func (c Command) circumstances() circumstances.Circumstances { return c.circumstance }

func (r Reported) CoverageUnmeasured() bool {
	return r.CoverageGap == "tests_failed" || r.CoverageGap == "no_data"
}
