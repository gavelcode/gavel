package reportchecks

import (
	"fmt"
	"strings"
)

type Command struct {
	workspace    string
	project      string
	commit       string
	checkName    string
	newOnly      bool
	prNumber     int
	emptyOptions []string
}

type EmptyOptionError struct{ Option string }

func (e EmptyOptionError) Error() string {
	return fmt.Sprintf("%s: --%s was given empty: name a value, or leave the flag out (a variable that is not set expands to nothing)", ErrInvalidCommand.Error(), e.Option)
}

func (e EmptyOptionError) Unwrap() error { return ErrInvalidCommand }

func (c *Command) keep(option, value string, into *string) {
	if strings.TrimSpace(value) == "" {
		c.emptyOptions = append(c.emptyOptions, option)
		return
	}
	*into = value
}

type CommandOption func(*Command)

func WithProject(project string) CommandOption {
	return func(c *Command) { c.keep("project", project, &c.project) }
}

func WithCommit(commit string) CommandOption {
	return func(c *Command) { c.keep("commit", commit, &c.commit) }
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
	if len(cmd.emptyOptions) > 0 {
		return Command{}, EmptyOptionError{Option: cmd.emptyOptions[0]}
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

const DefaultCheckName = "gavel"

func (c Command) CheckName() string {
	if c.checkName == "" {
		return DefaultCheckName
	}
	return c.checkName
}
