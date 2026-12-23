package judge

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

type Command struct {
	tenantID      string
	caseFileID    string
	tracking      *evidencedto.Tracking
	baselineDelta *valueobjects.BaselineDelta
	unmeasured    *valueobjects.CoverageGapReason
	unmeasuredNew *valueobjects.CoverageGapReason
	testResult    *valueobjects.TestResult
}

func NewCommand(tenantID, caseFileID string, tracking *evidencedto.Tracking, opts ...CommandOption) (Command, error) {
	if tenantID == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if caseFileID == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	cmd := Command{
		tenantID:   tenantID,
		caseFileID: caseFileID,
		tracking:   tracking,
	}
	for _, opt := range opts {
		opt(&cmd)
	}
	return cmd, nil
}

type CommandOption func(*Command)

func WithBaselineDelta(delta *valueobjects.BaselineDelta) CommandOption {
	return func(c *Command) { c.baselineDelta = delta }
}

func WithUnmeasuredCoverage(reason valueobjects.CoverageGapReason) CommandOption {
	return func(c *Command) { c.unmeasured = &reason }
}

func WithUnmeasuredNewCode(reason valueobjects.CoverageGapReason) CommandOption {
	return func(c *Command) { c.unmeasuredNew = &reason }
}

func WithTestResult(result valueobjects.TestResult) CommandOption {
	return func(c *Command) { c.testResult = &result }
}

func (c Command) TestResult() *valueobjects.TestResult { return c.testResult }

func (c Command) UnmeasuredCoverage() *valueobjects.CoverageGapReason { return c.unmeasured }

func (c Command) UnmeasuredNewCode() *valueobjects.CoverageGapReason { return c.unmeasuredNew }

func (c Command) TenantID() string                           { return c.tenantID }
func (c Command) CaseFileID() string                         { return c.caseFileID }
func (c Command) Tracking() *evidencedto.Tracking            { return c.tracking }
func (c Command) BaselineDelta() *valueobjects.BaselineDelta { return c.baselineDelta }
