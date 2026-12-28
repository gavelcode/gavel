package reportchecks

import (
	"fmt"
	"strings"
)

type Command struct {
	workspace string
	project   string
	commit    string
	checkName string
	newOnly   bool
	prNumber  int
}

type CommandOption func(*Command)

func WithProject(project string) CommandOption {
	return func(c *Command) { c.project = project }
}

func WithCommit(commit string) CommandOption {
	return func(c *Command) { c.commit = commit }
}

func WithCheckName(name string) CommandOption {
	return func(c *Command) { c.checkName = name }
}

func OnlyNew() CommandOption {
	return func(c *Command) { c.newOnly = true }
}

func WithPullRequest(number int) CommandOption {
	return func(c *Command) { c.prNumber = number }
}

func NewCommand(workspace string, opts ...CommandOption) (Command, error) {
	cmd := Command{workspace: workspace}
	for _, opt := range opts {
		opt(&cmd)
	}
	if strings.TrimSpace(cmd.workspace) == "" {
		return Command{}, fmt.Errorf("%w: workspace must not be empty", ErrInvalidCommand)
	}
	if cmd.prNumber < 0 {
		return Command{}, fmt.Errorf("%w: pull request number must not be negative", ErrInvalidCommand)
	}
	return cmd, nil
}

func (c Command) Workspace() string { return c.workspace }
func (c Command) Project() string   { return c.project }
func (c Command) Commit() string    { return c.commit }
func (c Command) NewOnly() bool     { return c.newOnly }
func (c Command) PRNumber() int     { return c.prNumber }

const defaultCheckName = "gavel"

func (c Command) CheckName() string {
	if c.checkName == "" {
		return defaultCheckName
	}
	return c.checkName
}
