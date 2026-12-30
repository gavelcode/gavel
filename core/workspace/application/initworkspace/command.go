package initworkspace

import (
	"fmt"
	"strings"

	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

type ProjectAnswer struct {
	Name      string
	Pattern   string
	Languages []string
}

type Command struct {
	workspace   string
	configPath  string
	configGiven bool
	overwriting bool
	keeping     bool
	source      string
	name        gavelspacevo.GavelspaceID
	projects    []ProjectAnswer
}

type Option func(*Command)

func WithConfigPath(path string) Option {
	return func(c *Command) { c.configPath = path }
}

func WithGivenConfigPath(path string) Option {
	return func(c *Command) { c.configPath, c.configGiven = path, true }
}

func Overwriting() Option {
	return func(c *Command) { c.overwriting = true }
}

func KeepingDeclaration() Option {
	return func(c *Command) { c.keeping = true }
}

func NewStartCommand(workspace, name string, projects []ProjectAnswer, opts ...Option) (Command, error) {
	if strings.TrimSpace(workspace) == "" {
		return Command{}, fmt.Errorf("%w: workspace must not be empty", ErrInvalidCommand)
	}
	declarationName, err := gavelspacevo.NewGavelspaceID(name)
	if err != nil {
		return Command{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	if len(projects) == 0 {
		return Command{}, fmt.Errorf("%w: at least one project is required", ErrInvalidCommand)
	}
	trimmed := make([]ProjectAnswer, 0, len(projects))
	for index, project := range projects {
		project.Name = strings.TrimSpace(project.Name)
		project.Pattern = strings.TrimSpace(project.Pattern)
		if project.Name == "" {
			return Command{}, fmt.Errorf("%w: projects[%d] has no name", ErrInvalidCommand, index)
		}
		if len(project.Languages) == 0 {
			return Command{}, fmt.Errorf("%w: project %q has no language", ErrInvalidCommand, project.Name)
		}
		trimmed = append(trimmed, project)
	}
	command := Command{workspace: workspace, name: declarationName, projects: trimmed}
	for _, opt := range opts {
		opt(&command)
	}
	if err := command.refuseEmptyConfig(); err != nil {
		return Command{}, err
	}
	return command, nil
}

func NewReapplyCommand(workspace, source string, opts ...Option) (Command, error) {
	if strings.TrimSpace(workspace) == "" {
		return Command{}, fmt.Errorf("%w: workspace must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(source) == "" {
		return Command{}, fmt.Errorf("%w: the file to reapply must not be empty", ErrInvalidCommand)
	}
	command := Command{workspace: workspace, source: source, overwriting: true}
	for _, opt := range opts {
		opt(&command)
	}
	command.overwriting = true
	if err := command.refuseEmptyConfig(); err != nil {
		return Command{}, err
	}
	return command, nil
}

func (c Command) refuseEmptyConfig() error {
	if c.configGiven && strings.TrimSpace(c.configPath) == "" {
		return fmt.Errorf("%w: the config path was given empty: give the path of the gavel.yaml, or leave --config out", ErrInvalidCommand)
	}
	return nil
}

func (c Command) Workspace() string  { return c.workspace }
func (c Command) ConfigPath() string { return c.configPath }
func (c Command) Overwriting() bool  { return c.overwriting }
func (c Command) Source() string     { return c.source }
func (c Command) Keeping() bool      { return c.keeping }
func (c Command) reapplies() bool    { return c.source != "" }
