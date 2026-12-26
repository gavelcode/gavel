package updatedefaultbranch

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Command struct {
	tenantID  tenant.TenantID
	projectID valueobjects.ProjectID
	branch    string
}

func NewCommand(rawTenantID, rawProjectID, branch string) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(rawProjectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	projectID, err := valueobjects.ParseProjectID(rawProjectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	return Command{tenantID: tenantID, projectID: projectID, branch: branch}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }

func (c Command) ProjectID() valueobjects.ProjectID { return c.projectID }

func (c Command) Branch() string { return c.branch }
