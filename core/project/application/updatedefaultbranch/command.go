package updatedefaultbranch

import (
	"fmt"
	"strings"
)

type Command struct {
	tenantID  string
	projectID string
	branch    string
}

func NewCommand(tenantID, projectID, branch string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	return Command{tenantID: tenantID, projectID: projectID, branch: branch}, nil
}

func (c Command) TenantID() string { return c.tenantID }

func (c Command) ProjectID() string { return c.projectID }

func (c Command) Branch() string { return c.branch }
