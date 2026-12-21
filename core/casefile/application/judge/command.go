package judge

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefile "github.com/usegavel/gavel/core/casefile/domain/model"
)

type Command struct {
	tenantID   string
	caseFileID string
	tracking   *evidencedto.Tracking
	deltaInput *casefile.DeltaInput
	unmeasured *casefile.CoverageGapReason
	testResult *casefile.TestResult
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

func WithDeltaInput(d *casefile.DeltaInput) CommandOption {
	return func(c *Command) { c.deltaInput = d }
}

func WithUnmeasuredCoverage(reason casefile.CoverageGapReason) CommandOption {
	return func(c *Command) { c.unmeasured = &reason }
}

func WithTestResult(result casefile.TestResult) CommandOption {
	return func(c *Command) { c.testResult = &result }
}

func (c Command) TestResult() *casefile.TestResult { return c.testResult }

func (c Command) UnmeasuredCoverage() *casefile.CoverageGapReason { return c.unmeasured }

func (c Command) TenantID() string                 { return c.tenantID }
func (c Command) CaseFileID() string               { return c.caseFileID }
func (c Command) Tracking() *evidencedto.Tracking  { return c.tracking }
func (c Command) DeltaInput() *casefile.DeltaInput { return c.deltaInput }
