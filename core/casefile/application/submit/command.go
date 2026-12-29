package submit

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Command struct {
	tenantID         tenant.TenantID
	projectID        projectvo.ProjectID
	commitSHA        string
	branch           string
	evidences        []evidencedto.Evidence
	fileCoverage     []evidencedto.FileCoverage
	quick            bool
	absolute         bool
	noBaselineUpdate bool
	partOfTheProject bool
	scopePattern     string
	scopeExcludes    []string
	hasScope         bool
	reported         finalize.Reported
	startedAt        time.Time
}

func NewCommand(
	rawTenantID, rawProjectID, commitSHA, branch string,
	evidences []evidencedto.Evidence,
	reported finalize.Reported,
	fileCoverage []evidencedto.FileCoverage,
	quick, absolute bool,
	startedAt time.Time,
) (Command, error) {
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
		return Command{}, fmt.Errorf("%w: commit_sha must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	return Command{
		tenantID:     tenantID,
		projectID:    projectID,
		commitSHA:    commitSHA,
		branch:       branch,
		evidences:    evidences,
		fileCoverage: fileCoverage,
		quick:        quick,
		absolute:     absolute,
		reported:     reported,
		startedAt:    startedAt,
	}, nil
}

func (c Command) TenantID() tenant.TenantID                { return c.tenantID }
func (c Command) ProjectID() projectvo.ProjectID           { return c.projectID }
func (c Command) CommitSHA() string                        { return c.commitSHA }
func (c Command) Branch() string                           { return c.branch }
func (c Command) Evidences() []evidencedto.Evidence        { return c.evidences }
func (c Command) FileCoverage() []evidencedto.FileCoverage { return c.fileCoverage }
func (c Command) Quick() bool                              { return c.quick }
func (c Command) Absolute() bool                           { return c.absolute }
func (c Command) NoBaselineUpdate() bool                   { return c.noBaselineUpdate }

func (c Command) PartOfTheProject() bool { return c.partOfTheProject }

func (c Command) OverPartOfTheProject() Command {
	c.partOfTheProject = true
	return c
}

func (c Command) WithoutBaselineUpdate(skip bool) Command {
	c.noBaselineUpdate = skip
	return c
}

func (c Command) LookingAt(pattern string, excludes []string) Command {
	c.scopePattern, c.scopeExcludes, c.hasScope = pattern, append([]string(nil), excludes...), true
	return c
}

func (c Command) Reported() finalize.Reported { return c.reported }

func (c Command) StartedAt() time.Time { return c.startedAt }
