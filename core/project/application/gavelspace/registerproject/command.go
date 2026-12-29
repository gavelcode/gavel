package registerproject

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

type Command struct {
	tenantID       tenant.TenantID
	gavelspaceName gavelspacevo.GavelspaceID
	projectID      projectvo.ProjectID
}

func NewCommand(tenantID, gavelspaceName, projectID string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	name, err := gavelspacevo.NewGavelspaceID(gavelspaceName)
	if err != nil {
		return Command{}, fmt.Errorf("%w: gavelspace name: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: project_id must not be empty", ErrInvalidCommand)
	}
	projectKey, err := projectvo.ParseProjectID(projectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	return Command{tenantID: tenantKey, gavelspaceName: name, projectID: projectKey}, nil
}

func (c Command) TenantID() tenant.TenantID               { return c.tenantID }
func (c Command) GavelspaceID() gavelspacevo.GavelspaceID { return c.gavelspaceName }
func (c Command) ProjectID() projectvo.ProjectID          { return c.projectID }
