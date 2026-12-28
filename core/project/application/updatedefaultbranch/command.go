package updatedefaultbranch

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/reviseproject"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Command struct {
	tenantID tenant.TenantID
	target   reviseproject.Target
	branch   string
}

func NewCommand(rawTenantID, rawProjectID string, branch string) (Command, error) {
	if strings.TrimSpace(rawProjectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	projectID, err := valueobjects.ParseProjectID(rawProjectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	return newCommand(rawTenantID, reviseproject.ByID(projectID), branch)
}

func NewCommandByKey(rawTenantID, rawProjectKey string, branch string) (Command, error) {
	if strings.TrimSpace(rawProjectKey) == "" {
		return Command{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidCommand)
	}
	projectTarget, err := reviseproject.ByKeyText(rawProjectKey)
	if err != nil {
		return Command{}, fmt.Errorf("read the project key of the command: %w", err)
	}
	return newCommand(rawTenantID, projectTarget, branch)
}

func newCommand(rawTenantID string, projectTarget reviseproject.Target, branch string) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	return Command{tenantID: tenantID, target: projectTarget, branch: branch}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }

func (c Command) ProjectID() valueobjects.ProjectID { return c.target.ID() }

func (c Command) ProjectKey() valueobjects.Key { return c.target.Key() }

func (c Command) Target() reviseproject.Target { return c.target }

func (c Command) Branch() string { return c.branch }
