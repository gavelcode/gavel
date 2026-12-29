package judgeworkspace

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var ErrInvalidCommand = failure.New("invalid judge command", failure.Validation)

type PullRequest struct {
	Number int
	Title  string
	Author string
	Branch string
	Target string
}

type PullRequestField string

const (
	PullRequestNumber PullRequestField = "number"
	PullRequestTitle  PullRequestField = "title"
	PullRequestAuthor PullRequestField = "author"
	PullRequestBranch PullRequestField = "branch"
	PullRequestTarget PullRequestField = "target"
)

type PullRequestProblem string

const (
	NumberNotPositive PullRequestProblem = "the number must be positive"
	NeedsTheTitle     PullRequestProblem = "a pull request is filed with a title"
	NeedsTheNumber    PullRequestProblem = "it only means something with the number of the pull request"
)

type PullRequestError struct {
	Field   PullRequestField
	Problem PullRequestProblem
}

func (e PullRequestError) Error() string {
	return fmt.Sprintf("%s: pull request %s: %s", ErrInvalidCommand.Error(), e.Field, e.Problem)
}

func (e PullRequestError) Unwrap() error { return ErrInvalidCommand }

func (p PullRequest) check() error {
	if p.Number < 0 {
		return PullRequestError{Field: PullRequestNumber, Problem: NumberNotPositive}
	}
	if p.Number > 0 {
		if strings.TrimSpace(p.Title) == "" {
			return PullRequestError{Field: PullRequestTitle, Problem: NeedsTheTitle}
		}
		return nil
	}
	for _, given := range []struct {
		field PullRequestField
		value string
	}{{PullRequestTitle, p.Title}, {PullRequestAuthor, p.Author}, {PullRequestBranch, p.Branch}, {PullRequestTarget, p.Target}} {
		if given.value != "" {
			return PullRequestError{Field: given.field, Problem: NeedsTheNumber}
		}
	}
	return nil
}

type Command struct {
	workspace             string
	config                string
	project               string
	targetFile            string
	serverAddress         string
	serverToken           string
	commit                string
	branch                string
	absolute              bool
	findingsOnly          bool
	withoutBaselineUpdate bool
	dryRun                bool
	pullRequest           PullRequest
}

type CommandOption func(*Command)

func WithConfig(path string) CommandOption {
	return func(c *Command) { c.config = path }
}

func WithProject(name string) CommandOption {
	return func(c *Command) { c.project = name }
}

func WithTargetFile(file string) CommandOption {
	return func(c *Command) { c.targetFile = file }
}

func WithServer(address, token string) CommandOption {
	return func(c *Command) {
		c.serverAddress = address
		c.serverToken = token
	}
}

func WithCommit(sha string) CommandOption {
	return func(c *Command) { c.commit = sha }
}

func WithBranch(name string) CommandOption {
	return func(c *Command) { c.branch = name }
}

func Absolute() CommandOption {
	return func(c *Command) { c.absolute = true }
}

func FindingsOnly() CommandOption {
	return func(c *Command) { c.findingsOnly = true }
}

func WithoutBaselineUpdate() CommandOption {
	return func(c *Command) { c.withoutBaselineUpdate = true }
}

func DryRun() CommandOption {
	return func(c *Command) {
		c.dryRun = true
		c.withoutBaselineUpdate = true
	}
}

func WithPullRequest(pullRequest PullRequest) CommandOption {
	return func(c *Command) { c.pullRequest = pullRequest }
}

func NewCommand(workspace string, opts ...CommandOption) (Command, error) {
	if workspace == "" {
		return Command{}, fmt.Errorf("%w: workspace must not be empty", ErrInvalidCommand)
	}
	command := Command{workspace: workspace}
	for _, opt := range opts {
		opt(&command)
	}
	if err := command.pullRequest.check(); err != nil {
		return Command{}, err
	}
	return command, nil
}

func (c Command) Workspace() string { return c.workspace }

func (c Command) options() runOptions {
	return runOptions{Quick: c.findingsOnly, NoBaselineUpdate: c.withoutBaselineUpdate}
}
