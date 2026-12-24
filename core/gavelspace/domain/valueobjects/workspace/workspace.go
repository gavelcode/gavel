package workspace

import (
	"fmt"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
)

type Workspace struct {
	server       valueobjects.ServerConfig
	bazelConfigs []string
	architecture *archpolicy.Policy
}

func New(server valueobjects.ServerConfig, bazelConfigs []string) (Workspace, error) {
	for _, name := range bazelConfigs {
		if err := validateBazelConfigName(name); err != nil {
			return Workspace{}, err
		}
	}
	return Workspace{
		server:       server,
		bazelConfigs: slices.Clone(bazelConfigs),
	}, nil
}

func (w Workspace) GovernedBy(policy archpolicy.Policy) Workspace {
	w.architecture = &policy
	return w
}

func (w Workspace) Server() valueobjects.ServerConfig { return w.server }

func (w Workspace) BazelConfigs() []string {
	copied := make([]string, len(w.bazelConfigs))
	copy(copied, w.bazelConfigs)
	return copied
}

func (w Workspace) Architecture() (archpolicy.Policy, bool) {
	if w.architecture == nil {
		return archpolicy.Policy{}, false
	}
	return *w.architecture, true
}

func validateBazelConfigName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: must not be empty", ErrInvalidBazelConfig)
	}
	if strings.ContainsAny(name, " \t\n=") {
		return fmt.Errorf("%w: %q must not contain whitespace or '='", ErrInvalidBazelConfig, name)
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("%w: %q must not start with '-'", ErrInvalidBazelConfig, name)
	}
	return nil
}
