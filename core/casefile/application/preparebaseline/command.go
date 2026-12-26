package preparebaseline

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectInput struct {
	ID            string
	Key           string
	Name          string
	DefaultBranch string
}

type Project struct {
	ID            projectvo.ProjectID
	Key           string
	Name          string
	DefaultBranch string
}

type Command struct {
	tenantID tenant.TenantID
	projects []Project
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
	parsed := make([]Project, 0, len(projects))
	for _, input := range projects {
		if strings.TrimSpace(input.Name) == "" {
			return Command{}, fmt.Errorf("%w: project name must not be empty", ErrInvalidCommand)
		}
		if strings.TrimSpace(input.Key) == "" {
			return Command{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidCommand)
		}
		projectID, err := projectvo.ParseProjectID(input.ID)
		if err != nil {
			return Command{}, fmt.Errorf("%w: id of project %s: %w", ErrInvalidCommand, input.Name, err)
		}
		parsed = append(parsed, Project{ID: projectID, Key: input.Key, Name: input.Name, DefaultBranch: input.DefaultBranch})
	}
	return Command{tenantID: tenantID, projects: parsed}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }
func (c Command) Projects() []Project       { return append([]Project(nil), c.projects...) }
