package workspace

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Workspace struct {
	server       valueobjects.ServerConfig
	bazelConfigs []string
	architecture *archpolicy.Policy
	plans        map[projectvo.ProjectID]analysisplan.Plan
}

func New(server valueobjects.ServerConfig, bazelConfigs []string, plans map[projectvo.ProjectID]analysisplan.Plan) (Workspace, error) {
	for _, name := range bazelConfigs {
		if err := validateBazelConfigName(name); err != nil {
			return Workspace{}, err
		}
	}
	for projectID := range plans {
		if projectID.IsZero() {
			return Workspace{}, fmt.Errorf("%w: a plan must belong to a project", ErrInvalidWorkspace)
		}
	}
	return Workspace{
		server:       server,
		bazelConfigs: slices.Clone(bazelConfigs),
		plans:        maps.Clone(plans),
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

func (w Workspace) PlanOf(projectID projectvo.ProjectID) (analysisplan.Plan, bool) {
	plan, found := w.plans[projectID]
	return plan, found
}

func (w Workspace) Architecture() (archpolicy.Policy, bool) {
	if w.architecture == nil {
		return archpolicy.Policy{}, false
	}
	return *w.architecture, true
}

func validateBazelConfigName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: config name must not be empty", ErrInvalidBazelConfig)
	}
	if strings.ContainsAny(name, " \t\n=") {
		return fmt.Errorf("%w: invalid config name %q: must not contain whitespace or '='", ErrInvalidBazelConfig, name)
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("%w: invalid config name %q: must not start with '-'", ErrInvalidBazelConfig, name)
	}
	return nil
}
