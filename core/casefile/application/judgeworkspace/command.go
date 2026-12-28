package judgeworkspace

import (
	"fmt"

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
	if command.pullRequest.Number < 0 {
		return Command{}, fmt.Errorf("%w: pull request number must not be negative", ErrInvalidCommand)
	}
	return command, nil
}

func (c Command) Workspace() string { return c.workspace }

func (c Command) options() runOptions {
	return runOptions{Quick: c.findingsOnly, NoBaselineUpdate: c.withoutBaselineUpdate}
}
