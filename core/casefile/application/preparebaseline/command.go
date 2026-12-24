package preparebaseline

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type ProjectInput struct {
	ID            string
	Key           string
	Name          string
	DefaultBranch string
}

type Command struct {
	tenantID tenant.TenantID
	projects []ProjectInput
}

func NewCommand(rawTenantID string, projects []ProjectInput) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if len(projects) == 0 {
		return Command{}, fmt.Errorf("%w: at least one project is required", ErrInvalidCommand)
	}
	for _, p := range projects {
		if strings.TrimSpace(p.Name) == "" {
			return Command{}, fmt.Errorf("%w: project name must not be empty", ErrInvalidCommand)
		}
		if strings.TrimSpace(p.Key) == "" {
			return Command{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidCommand)
		}
	}
	cp := make([]ProjectInput, len(projects))
	copy(cp, projects)
	return Command{tenantID: tenantID, projects: cp}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }
func (c Command) Projects() []ProjectInput  { return c.projects }
