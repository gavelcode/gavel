package declaredproject

import (
	"fmt"
	"slices"
	"strings"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
)

type Project struct {
	name          string
	pattern       projectvo.TargetPattern
	defaultBranch *string
	languages     []string
	gate          []GateRule
	plan          analysisplan.Plan
}

type settings struct {
	defaultBranch *string
	gateWritten   bool
}

type Option func(*settings)

func FollowingBranch(branch string) Option {
	return func(s *settings) { s.defaultBranch = &branch }
}

func GateWritten() Option {
	return func(s *settings) { s.gateWritten = true }
}

func New(name string, pattern projectvo.TargetPattern, languages []string, gate []GateRule, plan analysisplan.Plan, opts ...Option) (Project, error) {
	if err := checkNameIsAPath(name); err != nil {
		return Project{}, err
	}
	if pattern.IsZero() {
		return Project{}, fmt.Errorf("%w: pattern must not be empty", ErrInvalidDeclaration)
	}
	var chosen settings
	for _, opt := range opts {
		opt(&chosen)
	}
	if chosen.gateWritten && len(gate) == 0 {
		return Project{}, EmptyGateError{}
	}
	return Project{
		name:          name,
		pattern:       pattern,
		defaultBranch: chosen.defaultBranch,
		languages:     slices.Clone(languages),
		gate:          slices.Clone(gate),
		plan:          plan,
	}, nil
}

func (p Project) Name() string                     { return p.name }
func (p Project) Pattern() projectvo.TargetPattern { return p.pattern }

func (p Project) DefaultBranch() (string, bool) {
	if p.defaultBranch == nil {
		return "", false
	}
	return *p.defaultBranch, true
}

func (p Project) Languages() []string     { return slices.Clone(p.languages) }
func (p Project) Gate() []GateRule        { return slices.Clone(p.gate) }
func (p Project) Plan() analysisplan.Plan { return p.plan }

func (p Project) KeyProblem() error {
	if strings.TrimSpace(p.name) != "" && p.Key() == "" {
		return ErrNameWithoutKey
	}
	return nil
}

func (p Project) Key() string {
	slug := strings.ToLower(strings.TrimSpace(p.name))
	slug = strings.ReplaceAll(slug, " ", "-")
	slug = strings.ReplaceAll(slug, "_", "-")
	var builder strings.Builder
	for _, c := range slug {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			builder.WriteRune(c)
		}
	}
	return strings.Trim(builder.String(), "-")
}

func checkNameIsAPath(name string) error {
	if strings.TrimSpace(name) == "" {
		return nil
	}
	for _, part := range strings.Split(name, "/") {
		switch strings.TrimSpace(part) {
		case "", ".", "..":
			return fmt.Errorf("%w: project %q: the name is the folder of its baseline, so it must be a relative path of plain names between slashes, as in \"team/app\"; empty, \".\" and \"..\" parts are not allowed", ErrInvalidDeclaration, name)
		}
	}
	return nil
}
