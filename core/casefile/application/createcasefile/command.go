package createcasefile

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Command struct {
	tenantID  tenant.TenantID
	projectID projectvo.ProjectID
	commitSHA string
	branch    string
	startedAt time.Time
	absolute  bool

	gavelspace    string
	hasGavelspace bool

	scope         projectvo.Scope
	hasScope      bool
	scopePattern  string
	scopeExcludes []string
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
		return Command{}, fmt.Errorf("%w: project_id must not be empty", ErrInvalidCommand)
	}
	projectID, err := projectvo.ParseProjectID(rawProjectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(commitSHA) == "" {
		return Command{}, fmt.Errorf("%w: commit_sha must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	if startedAt.IsZero() {
		return Command{}, fmt.Errorf("%w: started_at must not be zero", ErrInvalidCommand)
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
	if cmd.hasGavelspace && cmd.gavelspace == "" {
		return Command{}, fmt.Errorf("%w: gavelspace must not be empty", ErrInvalidCommand)
	}
	if cmd.hasScope {
		scope, err := scopeOf(cmd.scopePattern, cmd.scopeExcludes)
		if err != nil {
			return Command{}, fmt.Errorf("%w: scope: %w", ErrInvalidCommand, err)
		}
		cmd.scope = scope
	}
	return cmd, nil
}

func (c Command) TenantID() tenant.TenantID      { return c.tenantID }
func (c Command) ProjectID() projectvo.ProjectID { return c.projectID }
func (c Command) CommitSHA() string              { return c.commitSHA }
func (c Command) Branch() string                 { return c.branch }
func (c Command) StartedAt() time.Time           { return c.startedAt }
func (c Command) Absolute() bool                 { return c.absolute }

func (c Command) Gavelspace() (string, bool) { return c.gavelspace, c.hasGavelspace }

func (c Command) Scope() (projectvo.Scope, bool) { return c.scope, c.hasScope }

func scopeOf(pattern string, excludes []string) (projectvo.Scope, error) {
	parsedPattern, err := projectvo.NewTargetPattern(pattern)
	if err != nil {
		return projectvo.Scope{}, fmt.Errorf("pattern: %w", err)
	}
	parsedExcludes := make([]projectvo.TargetPattern, 0, len(excludes))
	for _, exclude := range excludes {
		parsed, err := projectvo.NewTargetPattern(exclude)
		if err != nil {
			return projectvo.Scope{}, fmt.Errorf("exclude: %w", err)
		}
		parsedExcludes = append(parsedExcludes, parsed)
	}
	scope, err := projectvo.NewScope(parsedPattern, parsedExcludes)
	if err != nil {
		return projectvo.Scope{}, fmt.Errorf("scope: %w", err)
	}
	return scope, nil
}
