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
	tenantID         string
	caseFileID       string
	quick            bool
	absolute         bool
	noBaselineUpdate bool
	fileCoverage     []standing.FileCoverage
	circumstance     circumstances.Circumstances
	reportErr        error
}

func NewCommand(tenantID, caseFileID string, opts ...Option) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(caseFileID) == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	cmd := Command{tenantID: tenantID, caseFileID: caseFileID, circumstance: circumstances.New()}
	for _, opt := range opts {
		opt(&cmd)
	}
	if cmd.reportErr != nil {
		return Command{}, cmd.reportErr
	}
	return cmd, nil
}

type Option func(*Command)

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

func WithReported(reported Reported) Option {
	return func(cmd *Command) {
		circumstance, err := circumstancesOf(reported)
		if err != nil {
			cmd.reportErr = err
			return
		}
		cmd.circumstance = circumstance
	}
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

func (c Command) TenantID() string                      { return c.tenantID }
func (c Command) CaseFileID() string                    { return c.caseFileID }
func (c Command) Quick() bool                           { return c.quick }
func (c Command) Absolute() bool                        { return c.absolute }
func (c Command) NoBaselineUpdate() bool                { return c.noBaselineUpdate }
func (c Command) FileCoverage() []standing.FileCoverage { return c.fileCoverage }

func (c Command) circumstances() circumstances.Circumstances { return c.circumstance }
