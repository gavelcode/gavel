package create

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type Command struct {
	tenantID         string
	key              string
	name             string
	targetPattern    string
	targetPatternSet bool
	defaultBranch    string
	defaultBranchSet bool
	languageNames    []string
	languages        []language.Language
	gateInput        *gateinput.Input
	gatePolicy       gatepolicy.Policy
}

type Option func(*Command)

func WithDefaultBranch(branch string) Option {
	return func(c *Command) {
		c.defaultBranch = branch
		c.defaultBranchSet = true
	}
}

func WithLanguages(names []string) Option {
	return func(c *Command) { c.languageNames = names }
}

func WithGate(input gateinput.Input) Option {
	return func(c *Command) { c.gateInput = &input }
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
	if cmd.defaultBranchSet && strings.TrimSpace(cmd.defaultBranch) == "" {
		return Command{}, fmt.Errorf("%w: defaultBranch must not be empty", ErrInvalidCommand)
	}
	for i, name := range cmd.languageNames {
		parsed, err := language.NewLanguage(name)
		if err != nil {
			return Command{}, fmt.Errorf("%w: languages[%d]: %s", ErrInvalidCommand, i, err.Error())
		}
		cmd.languages = append(cmd.languages, parsed)
	}
	if cmd.gateInput != nil {
		policy, err := cmd.gateInput.Policy()
		if err != nil {
			return Command{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
		}
		cmd.gatePolicy = policy
	}
	return cmd, nil
}

func (c Command) TenantID() string      { return c.tenantID }
func (c Command) Key() string           { return c.key }
func (c Command) Name() string          { return c.name }
func (c Command) TargetPattern() string { return c.targetPattern }
func (c Command) DefaultBranch() string { return c.defaultBranch }

func (c Command) Languages() []language.Language {
	copied := make([]language.Language, len(c.languages))
	copy(copied, c.languages)
	return copied
}

func (c Command) Gate() gatepolicy.Policy { return c.gatePolicy }
