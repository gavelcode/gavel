package createcasefile

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Command struct {
	tenantID  tenant.TenantID
	projectID projectvo.ProjectID
	commitSHA string
	branch    string
	startedAt time.Time
	absolute  bool
}

func NewCommand(rawTenantID, rawProjectID, commitSHA, branch string, startedAt time.Time, opts ...Option) (Command, error) {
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
	projectID, err := projectvo.ParseProjectID(rawProjectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(commitSHA) == "" {
		return Command{}, fmt.Errorf("%w: commitSHA must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	if startedAt.IsZero() {
		return Command{}, fmt.Errorf("%w: startedAt must not be zero", ErrInvalidCommand)
	}
	cmd := Command{
		tenantID:  tenantID,
		projectID: projectID,
		commitSHA: commitSHA,
		branch:    branch,
		startedAt: startedAt,
	}
	for _, opt := range opts {
		opt(&cmd)
	}
	return cmd, nil
}

func (c Command) TenantID() tenant.TenantID      { return c.tenantID }
func (c Command) ProjectID() projectvo.ProjectID { return c.projectID }
func (c Command) CommitSHA() string              { return c.commitSHA }
func (c Command) Branch() string                 { return c.branch }
func (c Command) StartedAt() time.Time           { return c.startedAt }
func (c Command) Absolute() bool                 { return c.absolute }
