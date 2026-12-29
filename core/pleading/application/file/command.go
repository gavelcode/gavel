package file

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Command struct {
	tenantID   tenant.TenantID
	projectID  projectvo.ProjectID
	projectKey projectvo.Key
	number     pleadingvo.Number
	proposal   pleadingvo.Proposal
	commit     pleadingvo.Commit
	runBranch  pleadingvo.RunBranch
}

func NewCommand(tenantID, projectID string, number int, title, petitioner, sourceBranch, targetBranch, commitSHA, runBranch string) (Command, error) {
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: project_id must not be empty", ErrInvalidCommand)
	}
	parsedProjectID, err := projectvo.ParseProjectID(projectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	command, err := newCommand(tenantID, number, title, petitioner, sourceBranch, targetBranch, commitSHA, runBranch)
	if err != nil {
		return Command{}, err
	}
	command.projectID = parsedProjectID
	return command, nil
}

func NewCommandByKey(tenantID, projectKey string, number int, title, petitioner, sourceBranch, targetBranch, commitSHA, runBranch string) (Command, error) {
	if strings.TrimSpace(projectKey) == "" {
		return Command{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidCommand)
	}
	key, err := projectvo.NewKey(projectKey)
	if err != nil {
		return Command{}, fmt.Errorf("%w: %q is not a project key: %w", ErrUnknownProject, projectKey, err)
	}
	command, err := newCommand(tenantID, number, title, petitioner, sourceBranch, targetBranch, commitSHA, runBranch)
	if err != nil {
		return Command{}, err
	}
	command.projectKey = key
	return command, nil
}

func newCommand(tenantID string, number int, title, petitioner, sourceBranch, targetBranch, commitSHA, runBranch string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	parsedTenantID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	parsedNumber, err := pleadingvo.NewNumber(number)
	if err != nil {
		return Command{}, fmt.Errorf("file pull request: %w", err)
	}
	proposal, err := proposalOf(title, petitioner, sourceBranch, targetBranch)
	if err != nil {
		return Command{}, err
	}
	commit, err := pleadingvo.NewCommit(commitSHA)
	if err != nil {
		return Command{}, fmt.Errorf("file pull request: %w", err)
	}
	parsedRunBranch, err := pleadingvo.NewRunBranch(runBranch)
	if err != nil {
		return Command{}, fmt.Errorf("run branch: %w", err)
	}
	return Command{
		tenantID:  parsedTenantID,
		number:    parsedNumber,
		proposal:  proposal,
		commit:    commit,
		runBranch: parsedRunBranch,
	}, nil
}

func proposalOf(title, petitioner, sourceBranch, targetBranch string) (pleadingvo.Proposal, error) {
	parsedTitle, err := pleadingvo.NewTitle(title)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("file pull request: %w", err)
	}
	parsedPetitioner, err := pleadingvo.NewPetitioner(petitioner)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("file pull request: %w", err)
	}
	source, err := projectvo.NewBranch(sourceBranch)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("source branch: %w", err)
	}
	target, err := projectvo.NewBranch(targetBranch)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("target branch: %w", err)
	}
	proposal, err := pleadingvo.NewProposal(parsedTitle, parsedPetitioner, source, target)
	if err != nil {
		return pleadingvo.Proposal{}, fmt.Errorf("file pull request: %w", err)
	}
	return proposal, nil
}

func (c Command) TenantID() tenant.TenantID       { return c.tenantID }
func (c Command) ProjectID() projectvo.ProjectID  { return c.projectID }
func (c Command) ProjectKey() projectvo.Key       { return c.projectKey }
func (c Command) Number() pleadingvo.Number       { return c.number }
func (c Command) Proposal() pleadingvo.Proposal   { return c.proposal }
func (c Command) Commit() pleadingvo.Commit       { return c.commit }
func (c Command) RunBranch() pleadingvo.RunBranch { return c.runBranch }
