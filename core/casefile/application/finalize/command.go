package finalize

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Reported struct {
	Tests       string
	FailedTests []string
	CoverageGap string
	NewCodeGap  bool
	NotLookedAt []NotLookedAt
}

type NotLookedAt struct {
	Source string
	Place  string
}

const (
	MaxNotLookedAt      = 5000
	MaxNotLookedAtBytes = 1024
)

type Command struct {
	tenantID        tenant.TenantID
	caseFileID      casefilevo.CaseFileID
	circumstance    circumstances.Circumstances
	withoutBaseline bool
	fileCoverage    []standing.FileCoverage
}

type Option func(*Command)

func OverPartOfTheProject() Option {
	return func(c *Command) { c.circumstance = c.circumstance.OverPartOfTheProject() }
}

func WithoutTests() Option {
	return func(c *Command) { c.circumstance = c.circumstance.WithoutTests() }
}

func WithoutBaseline() Option {
	return func(c *Command) { c.withoutBaseline = true }
}

func WithFileCoverage(files []standing.FileCoverage) Option {
	return func(c *Command) { c.fileCoverage = files }
}

func NewCommand(rawTenantID, rawCaseFileID string, reported Reported, opts ...Option) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(rawCaseFileID) == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	caseFileID, err := casefilevo.ParseCaseFileID(rawCaseFileID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: case file id: %w", ErrInvalidCommand, err)
	}
	circumstance, err := circumstancesOf(reported)
	if err != nil {
		return Command{}, err
	}
	cmd := Command{tenantID: tenantID, caseFileID: caseFileID, circumstance: circumstance}
	for _, opt := range opts {
		opt(&cmd)
	}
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
		return circumstances.Circumstances{}, fmt.Errorf("%w: %w, got %q", ErrInvalidCommand, ErrUnknownTests, reported.Tests)
	}
	circumstance = circumstance.WithFailedTests(reported.FailedTests)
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
	left, err := notLookedAtOf(reported.NotLookedAt)
	if err != nil {
		return circumstances.Circumstances{}, err
	}
	return circumstance.NotLookingAt(left), nil
}

func notLookedAtOf(reported []NotLookedAt) ([]standing.Origin, error) {
	origins := make([]standing.Origin, 0, len(reported))
	for _, entry := range reported {
		if strings.TrimSpace(entry.Source) == "" {
			return nil, fmt.Errorf("%w: not_looked_at needs a source in every entry", ErrInvalidCommand)
		}
		if strings.TrimSpace(entry.Place) == "" {
			return nil, fmt.Errorf("%w: not_looked_at needs a place in every entry", ErrInvalidCommand)
		}
		if len(entry.Source) > MaxNotLookedAtBytes || len(entry.Place) > MaxNotLookedAtBytes {
			return nil, fmt.Errorf("%w: a source or place of not_looked_at has at most %d bytes", ErrInvalidCommand, MaxNotLookedAtBytes)
		}
		source, err := evidence.NewSource(entry.Source)
		if err != nil {
			return nil, fmt.Errorf("%w: not_looked_at has a source that is not valid: %w", ErrInvalidCommand, err)
		}
		origins = append(origins, standing.NewOrigin(source, entry.Place))
	}
	return origins, nil
}

func (c Command) TenantID() tenant.TenantID         { return c.tenantID }
func (c Command) CaseFileID() casefilevo.CaseFileID { return c.caseFileID }

func (c Command) circumstances() circumstances.Circumstances { return c.circumstance }

func (c Command) recordsBaseline() bool {
	return !c.withoutBaseline
}

func (c Command) baselineOptions() []recordbaseline.Option {
	return []recordbaseline.Option{recordbaseline.WithFileCoverage(c.fileCoverage)}
}
