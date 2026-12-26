package create

import (
	"errors"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type Command struct {
	tenantID         tenant.TenantID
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

func NewCommand(rawTenantID, key, name string, opts ...Option) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, blank(FieldTenantID, "tenantID")
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fieldError(FieldTenantID, -1, err, fmt.Sprintf("%s: tenant id: %s", ErrInvalidCommand, err))
	}
	if strings.TrimSpace(key) == "" {
		return Command{}, blank(FieldKey, "key")
	}
	if strings.TrimSpace(name) == "" {
		return Command{}, blank(FieldName, "name")
	}
	cmd := Command{tenantID: tenantID, key: key, name: name}
	for _, opt := range opts {
		opt(&cmd)
	}
	if cmd.targetPatternSet && strings.TrimSpace(cmd.targetPattern) == "" {
		return Command{}, blank(FieldTargetPattern, "targetPattern")
	}
	if cmd.defaultBranchSet && strings.TrimSpace(cmd.defaultBranch) == "" {
		return Command{}, blank(FieldDefaultBranch, "defaultBranch")
	}
	for i, name := range cmd.languageNames {
		parsed, err := language.NewLanguage(name)
		if err != nil {
			return Command{}, fieldError(FieldLanguages, i, err, fmt.Sprintf("%s: languages[%d]: %s", ErrInvalidCommand, i, err))
		}
		cmd.languages = append(cmd.languages, parsed)
	}
	if cmd.gateInput != nil {
		policy, err := cmd.gateInput.Policy()
		if err != nil {
			return Command{}, gateError(err)
		}
		cmd.gatePolicy = policy
	}
	return cmd, nil
}

func blank(field Field, label string) *FieldError {
	return fieldError(field, -1, ErrBlank, fmt.Sprintf("%s: %s %s", ErrInvalidCommand, label, ErrBlank))
}

func gateError(err error) *FieldError {
	message := fmt.Sprintf("%s: %s", ErrInvalidCommand, err)
	var broken *gateinput.RuleError
	if errors.As(err, &broken) {
		return fieldError(FieldGate, broken.Index(), broken.Cause(), message)
	}
	return fieldError(FieldGate, -1, err, message)
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }
func (c Command) Key() string               { return c.key }
func (c Command) Name() string              { return c.name }
func (c Command) TargetPattern() string     { return c.targetPattern }
func (c Command) DefaultBranch() string     { return c.defaultBranch }

func (c Command) Languages() []language.Language {
	copied := make([]language.Language, len(c.languages))
	copy(copied, c.languages)
	return copied
}

func (c Command) Gate() gatepolicy.Policy { return c.gatePolicy }
