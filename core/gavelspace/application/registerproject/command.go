package registerproject

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Command struct {
	tenantID       tenant.TenantID
	gavelspaceName valueobjects.GavelspaceID
	projectID      projectvo.ProjectID
	targetPattern  string
}

func NewCommand(tenantID, gavelspaceName, projectID, targetPattern string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(gavelspaceName) == "" {
		return Command{}, fmt.Errorf("%w: gavelspaceName must not be empty", ErrInvalidCommand)
	}
	name, err := valueobjects.NewGavelspaceID(gavelspaceName)
	if err != nil {
		return Command{}, fmt.Errorf("%w: gavelspace name: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	projectKey, err := projectvo.ParseProjectID(projectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(targetPattern) == "" {
		return Command{}, fmt.Errorf("%w: targetPattern must not be empty", ErrInvalidCommand)
	}
	return Command{
		tenantID:       tenantKey,
		gavelspaceName: name,
		projectID:      projectKey,
		targetPattern:  targetPattern,
	}, nil
}

func (c Command) TenantID() tenant.TenantID               { return c.tenantID }
func (c Command) GavelspaceID() valueobjects.GavelspaceID { return c.gavelspaceName }
func (c Command) ProjectID() projectvo.ProjectID          { return c.projectID }
func (c Command) TargetPattern() string                   { return c.targetPattern }
