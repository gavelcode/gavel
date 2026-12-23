package create

import (
	"fmt"
	"strings"
)

type Command struct {
	tenantID         string
	key              string
	name             string
	targetPattern    string
	targetPatternSet bool
	defaultBranch    string
}

type Option func(*Command)

func WithDefaultBranch(branch string) Option {
	return func(c *Command) { c.defaultBranch = branch }
}

func WithTargetPattern(pattern string) Option {
	return func(c *Command) {
		c.targetPattern = pattern
		c.targetPatternSet = true
	}
}

func NewCommand(tenantID, key, name string, opts ...Option) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(key) == "" {
		return Command{}, fmt.Errorf("%w: key must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(name) == "" {
		return Command{}, fmt.Errorf("%w: name must not be empty", ErrInvalidCommand)
	}
	cmd := Command{tenantID: tenantID, key: key, name: name}
	for _, opt := range opts {
		opt(&cmd)
	}
	if cmd.targetPatternSet && strings.TrimSpace(cmd.targetPattern) == "" {
		return Command{}, fmt.Errorf("%w: targetPattern must not be empty", ErrInvalidCommand)
	}
	return cmd, nil
}

func (c Command) TenantID() string      { return c.tenantID }
func (c Command) Key() string           { return c.key }
func (c Command) Name() string          { return c.name }
func (c Command) TargetPattern() string { return c.targetPattern }
func (c Command) DefaultBranch() string { return c.defaultBranch }
