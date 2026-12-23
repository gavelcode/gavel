package recordbaseline

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type Command struct {
	tenantID           string
	caseFileID         string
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
	return cmd, nil
}

func (c Command) TenantID() string                      { return c.tenantID }
func (c Command) CaseFileID() string                    { return c.caseFileID }
func (c Command) FileCoverage() []standing.FileCoverage { return c.fileCoverage }
func (c Command) CoverageUnmeasured() bool              { return c.coverageUnmeasured }
