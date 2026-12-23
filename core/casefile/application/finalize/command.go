package finalize

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type Reported struct {
	Tests       string
	CoverageGap string
	NewCodeGap  bool
}

type Command struct {
	tenantID          string
	caseFileID        string
	fingerprints      []string
	archIDs           []string
	quick             bool
	absolute          bool
	noBaselineUpdate  bool
	fileCoverage      []standing.FileCoverage
	unmeasured        *casefilevo.CoverageGapReason
	unmeasuredNewCode *casefilevo.CoverageGapReason
	testResult        *casefilevo.TestResult
	reportErr         error
}

func NewCommand(tenantID, caseFileID string, opts ...Option) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(caseFileID) == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	cmd := Command{tenantID: tenantID, caseFileID: caseFileID}
	for _, opt := range opts {
		opt(&cmd)
	}
	if cmd.reportErr != nil {
		return Command{}, cmd.reportErr
	}
	return cmd, nil
}

type Option func(*Command)

func WithFingerprints(fps []string) Option {
	return func(c *Command) { c.fingerprints = fps }
}

func WithArchIDs(ids []string) Option {
	return func(c *Command) { c.archIDs = ids }
}

func WithQuick(q bool) Option {
	return func(c *Command) { c.quick = q }
}

func WithAbsolute(a bool) Option {
	return func(c *Command) { c.absolute = a }
}

func WithoutBaselineUpdate(skip bool) Option {
	return func(c *Command) { c.noBaselineUpdate = skip }
}

func WithFileCoverage(fc []standing.FileCoverage) Option {
	return func(c *Command) { c.fileCoverage = fc }
}

func WithUnmeasuredCoverage(reason casefilevo.CoverageGapReason) Option {
	return func(c *Command) { c.unmeasured = &reason }
}

func WithUnmeasuredNewCode(reason casefilevo.CoverageGapReason) Option {
	return func(c *Command) { c.unmeasuredNewCode = &reason }
}

func WithTestResult(result casefilevo.TestResult) Option {
	return func(c *Command) { c.testResult = &result }
}

func WithReported(reported Reported) Option {
	return func(c *Command) {
		if err := c.apply(reported); err != nil {
			c.reportErr = err
		}
	}
}

func (c *Command) apply(reported Reported) error {
	switch reported.Tests {
	case "passed":
		c.testResult = testResult(casefilevo.TestsPassed)
	case "failed":
		c.testResult = testResult(casefilevo.TestsFailed)
	case "incomplete":
		c.testResult = testResult(casefilevo.TestsIncomplete)
	case "not_run":
	default:
		return fmt.Errorf("%w: tests must be one of passed, failed, incomplete, not_run, got %q", ErrInvalidCommand, reported.Tests)
	}
	switch reported.CoverageGap {
	case "":
	case "tests_failed":
		c.unmeasured = gapReason(casefilevo.CoverageTestsFailed)
	case "no_tests":
		c.unmeasured = gapReason(casefilevo.CoverageNoTests)
	case "no_data":
		c.unmeasured = gapReason(casefilevo.CoverageNoData)
	default:
		return fmt.Errorf("%w: coverage_gap must be one of tests_failed, no_tests, no_data, got %q", ErrInvalidCommand, reported.CoverageGap)
	}
	if reported.NewCodeGap {
		c.unmeasuredNewCode = gapReason(casefilevo.CoverageNewCodeUndetermined)
	}
	return nil
}

func testResult(result casefilevo.TestResult) *casefilevo.TestResult { return &result }

func gapReason(reason casefilevo.CoverageGapReason) *casefilevo.CoverageGapReason { return &reason }

func (c Command) TenantID() string                                  { return c.tenantID }
func (c Command) CaseFileID() string                                { return c.caseFileID }
func (c Command) Fingerprints() []string                            { return c.fingerprints }
func (c Command) ArchIDs() []string                                 { return c.archIDs }
func (c Command) Quick() bool                                       { return c.quick }
func (c Command) Absolute() bool                                    { return c.absolute }
func (c Command) NoBaselineUpdate() bool                            { return c.noBaselineUpdate }
func (c Command) FileCoverage() []standing.FileCoverage             { return c.fileCoverage }
func (c Command) UnmeasuredCoverage() *casefilevo.CoverageGapReason { return c.unmeasured }
func (c Command) UnmeasuredNewCode() *casefilevo.CoverageGapReason  { return c.unmeasuredNewCode }
func (c Command) TestResult() *casefilevo.TestResult                { return c.testResult }

func (c Command) circumstances() circumstances.Circumstances {
	circumstance := circumstances.New()
	if c.testResult != nil {
		circumstance = circumstance.WithTests(*c.testResult)
	}
	if c.unmeasured != nil {
		circumstance = circumstance.WithoutCoverage(*c.unmeasured)
	}
	if c.unmeasuredNewCode != nil {
		circumstance = circumstance.WithoutNewCodeCoverage(*c.unmeasuredNewCode)
	}
	return circumstance
}
