package file

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Command struct {
	tenantID     tenant.TenantID
	projectID    projectvo.ProjectID
	number       int
	title        string
	petitioner   string
	sourceBranch string
	targetBranch string
	commitSHA    string
}

func NewCommand(tenantID, projectID string, number int, title, petitioner, sourceBranch, targetBranch, commitSHA string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	parsedTenantID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	parsedProjectID, err := projectvo.ParseProjectID(projectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	if number <= 0 {
		return Command{}, fmt.Errorf("%w: number must be positive", ErrInvalidCommand)
	}
	if strings.TrimSpace(title) == "" {
		return Command{}, fmt.Errorf("%w: title must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(sourceBranch) == "" {
		return Command{}, fmt.Errorf("%w: sourceBranch must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(targetBranch) == "" {
		return Command{}, fmt.Errorf("%w: targetBranch must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(commitSHA) == "" {
		return Command{}, fmt.Errorf("%w: commitSHA must not be empty", ErrInvalidCommand)
	}
	return Command{
		tenantID:     parsedTenantID,
		projectID:    parsedProjectID,
		number:       number,
		title:        title,
		petitioner:   petitioner,
		sourceBranch: sourceBranch,
		targetBranch: targetBranch,
		commitSHA:    commitSHA,
	}, nil
}

func (c Command) TenantID() tenant.TenantID      { return c.tenantID }
func (c Command) ProjectID() projectvo.ProjectID { return c.projectID }
func (c Command) Number() int                    { return c.number }
func (c Command) Title() string                  { return c.title }
func (c Command) Petitioner() string             { return c.petitioner }
func (c Command) SourceBranch() string           { return c.sourceBranch }
func (c Command) TargetBranch() string           { return c.targetBranch }
func (c Command) CommitSHA() string              { return c.commitSHA }
