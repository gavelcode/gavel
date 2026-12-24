package recordbaseline

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Command struct {
	tenantID           tenant.TenantID
	caseFileID         casefilevo.CaseFileID
	fileCoverage       []standing.FileCoverage
	coverageUnmeasured bool
}

type Option func(*Command)

func WithFileCoverage(files []standing.FileCoverage) Option {
	return func(c *Command) { c.fileCoverage = files }
}

func WithUnmeasuredCoverage() Option {
	return func(c *Command) { c.coverageUnmeasured = true }
}

func NewCommand(rawTenantID, rawCaseFileID string, opts ...Option) (Command, error) {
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
	cmd := Command{tenantID: tenantID, caseFileID: caseFileID}
	for _, opt := range opts {
		opt(&cmd)
	}
	return cmd, nil
}

func (c Command) TenantID() tenant.TenantID             { return c.tenantID }
func (c Command) CaseFileID() casefilevo.CaseFileID     { return c.caseFileID }
func (c Command) FileCoverage() []standing.FileCoverage { return c.fileCoverage }
func (c Command) CoverageUnmeasured() bool              { return c.coverageUnmeasured }
