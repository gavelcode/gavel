package classify

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

type Command struct {
	tenantID  string
	projectID string
	branch    string
	findings  []finding.Finding
}

func NewCommand(tenantID, projectID, branch string, findings []finding.Finding) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	copied := make([]finding.Finding, len(findings))
	copy(copied, findings)
	return Command{
		tenantID:  tenantID,
		projectID: projectID,
		branch:    branch,
		findings:  copied,
	}, nil
}

func (c Command) TenantID() string  { return c.tenantID }
func (c Command) ProjectID() string { return c.projectID }
func (c Command) Branch() string    { return c.branch }

func (c Command) Findings() []finding.Finding {
	copied := make([]finding.Finding, len(c.findings))
	copy(copied, c.findings)
	return copied
}
