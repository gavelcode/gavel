package gavelconfig

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func ParseFile(path string) (WorkspaceConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return WorkspaceConfig{}, fmt.Errorf("%w: %s: %w", ErrReadConfig, path, err)
	}
	return Parse(data)
}

func Parse(data []byte) (WorkspaceConfig, error) {
	var dto configDTO
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&dto); err != nil {
		return WorkspaceConfig{}, fmt.Errorf("%w: %w", ErrParseConfig, err)
	}
	cfg, err := mapToDomain(dto)
	if err != nil {

		return WorkspaceConfig{}, fmt.Errorf("%w: %w", ErrParseConfig, err)
	}
	return cfg, nil
}

func mapToDomain(dto configDTO) (WorkspaceConfig, error) {
	if len(dto.Projects) == 0 {
		return WorkspaceConfig{}, fmt.Errorf("%w: must define at least one project", ErrParseConfig)
	}

	gavelspaceID, err := gavelspacevo.NewGavelspaceID(dto.Name)
	if err != nil {
		return WorkspaceConfig{}, fmt.Errorf("name: %w", err)
	}
	gavelspace, err := gavelspaceagg.NewGavelspace(tenant.LocalTenantID, gavelspaceID)
	if err != nil {
		return WorkspaceConfig{}, fmt.Errorf("name: %w", err)
	}

	defaultBranch, err := buildDefaultBranch(dto.DefaultBranch)
	if err != nil {
		return WorkspaceConfig{}, fmt.Errorf("default_branch: %w", err)
	}

	now := time.Now().UTC()
	projects := make([]projectagg.Project, 0, len(dto.Projects))
	plans := make(map[projectvo.ProjectID]analysisplan.Plan, len(dto.Projects))
	declaredAt := make(map[string]int, len(dto.Projects))

	for index, pdto := range dto.Projects {
		project, plan, err := buildProject(pdto, defaultBranch, now)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("projects[%d] %q: %w", index, pdto.Name, err)
		}
		if first, repeated := declaredAt[project.Key()]; repeated {
			return WorkspaceConfig{}, fmt.Errorf("projects[%d] %q: gives the key %q already given by projects[%d] %q", index, pdto.Name, project.Key(), first, dto.Projects[first].Name)
		}
		declaredAt[project.Key()] = index

		pattern, err := projectvo.NewTargetPattern(pdto.Pattern)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("projects[%d] %q: project ref: %w", index, pdto.Name, err)
		}
		ref, err := gavelspacevo.NewProjectRef(project.ID(), pattern)
		if err != nil {
			return WorkspaceConfig{}, fmt.Errorf("projects[%d] %q: project ref: %w", index, pdto.Name, err)
		}
		if err := gavelspace.AddProject(ref, now); err != nil {
			return WorkspaceConfig{}, fmt.Errorf("projects[%d] %q: %w", index, pdto.Name, err)
		}

		plans[project.ID()] = plan
		projects = append(projects, project)
	}

	if dto.RemovedFindingsSource.Kind != 0 {
		return WorkspaceConfig{}, errFindingsSourceRemoved
	}

	declared, err := workspace.New(gavelspacevo.NewServerConfig(dto.Server.URL, dto.Server.Token), dto.BazelConfig, plans)
	if err != nil {
		return WorkspaceConfig{}, fmt.Errorf("bazel_config: %w", err)
	}

	return WorkspaceConfig{
		gavelspace: gavelspace,
		projects:   projects,
		workspace:  declared,
	}, nil
}

func buildDefaultBranch(value *string) (*projectvo.Branch, error) {
	if value == nil {
		return nil, nil
	}
	branch, err := projectvo.NewBranch(*value)
	if err != nil {
		return nil, fmt.Errorf("new branch: %w", err)
	}
	return &branch, nil
}

func buildProject(dto projectDTO, defaultBranch *projectvo.Branch, now time.Time) (projectagg.Project, analysisplan.Plan, error) {
	key, err := projectvo.NewKey(slugify(dto.Name))
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("key: %w", err)
	}
	name, err := projectvo.NewName(dto.Name)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("name: %w", err)
	}
	pattern, err := projectvo.NewTargetPattern(dto.Pattern)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("pattern: %w", err)
	}
	var opts []projectagg.Option
	if defaultBranch != nil {
		opts = append(opts, projectagg.FollowingBranch(*defaultBranch))
	}
	project, err := projectagg.NewProject(tenant.LocalTenantID, key, name, pattern, now, opts...)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("new project: %w", err)
	}

	languages, selection, err := buildTooling(dto.Tooling)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("tooling: %w", err)
	}
	bridges, err := buildBridges(dto.Bridges)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, err
	}
	if len(languages) > 0 {
		if _, err := project.AdoptLanguages(languages, now); err != nil {
			return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("tooling: %w", err)
		}
	}

	policy, err := buildGatePolicy(dto.Gate)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, err
	}
	project.EnforceGate(policy, now)

	var excludes []projectvo.TargetPattern
	if len(dto.Exclude) > 0 {
		excludes, err = buildExcludes(dto.Exclude)
		if err != nil {
			return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("exclude: %w", err)
		}
	}
	scope, err := analysisplan.NewScope(pattern, excludes)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("exclude: %w", err)
	}
	coverage, err := buildCoverageOptions(dto.CoverageOptions)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, err
	}
	plan, err := analysisplan.NewPlan(scope, selection, bridges, coverage)
	if err != nil {
		return projectagg.Project{}, analysisplan.Plan{}, fmt.Errorf("bridges[]: %w", err)
	}

	return project, plan, nil
}

func buildCoverageOptions(dto *coverageOptionsDTO) (analysisplan.CoverageOptions, error) {
	if dto == nil {
		return analysisplan.CoverageOptions{}, nil
	}
	options, err := analysisplan.NewCoverageOptions(dto.TestSizeFilters, dto.TestTagFilters, dto.InstrumentationFilter)
	if err != nil {
		return analysisplan.CoverageOptions{}, fmt.Errorf("coverage_options: %w", err)
	}
	return options, nil
}

func buildExcludes(exclude []string) ([]projectvo.TargetPattern, error) {
	excludes := make([]projectvo.TargetPattern, 0, len(exclude))
	for _, value := range exclude {
		parsed, err := projectvo.NewTargetPattern(value)
		if err != nil {
			return nil, fmt.Errorf("%w: exclude %q is not a valid Bazel pattern", analysisplan.ErrInvalidPlan, value)
		}
		excludes = append(excludes, parsed)
	}
	return excludes, nil
}

func buildBridges(dtos []bridgeDTO) ([]analysisplan.Bridge, error) {
	bridges := make([]analysisplan.Bridge, 0, len(dtos))
	for index, dto := range dtos {
		bridge, err := analysisplan.NewBridge(dto.Name, dto.Aspect, dto.SARIFSuffix, dto.BuildFlags)
		if err != nil {
			return nil, fmt.Errorf("bridges[%d]: %w", index, err)
		}
		bridges = append(bridges, bridge)
	}
	return bridges, nil
}

func buildTooling(tooling map[string][]string) ([]language.Language, map[string][]string, error) {
	names := make([]string, 0, len(tooling))
	for name := range tooling {
		names = append(names, name)
	}
	sort.Strings(names)

	languages := make([]language.Language, 0, len(names))
	selection := make(map[string][]string, len(names))
	for _, name := range names {
		tools := tooling[name]
		if len(tools) == 0 {
			return nil, nil, fmt.Errorf("language %q must list at least one tool", name)
		}
		if name == catalog.CommonTooling {
			selection[name] = tools
			continue
		}
		lang, err := language.NewLanguage(name)
		if err != nil {
			return nil, nil, err
		}
		languages = append(languages, lang)
		selection[name] = tools
	}
	return languages, selection, nil
}

func buildGatePolicy(dto qualityGateDTO) (gatepolicy.Policy, error) {
	var rules []gatepolicy.Rule

	if dto.Findings != nil {
		rule, err := buildFindingsRule(*dto.Findings)
		if err != nil {
			return gatepolicy.Policy{}, fmt.Errorf("findings: %w", err)
		}
		rules = append(rules, rule)
	}

	if dto.Coverage != nil {
		rule, err := buildCoverageRule(*dto.Coverage)
		if err != nil {
			return gatepolicy.Policy{}, fmt.Errorf("coverage: %w", err)
		}
		rules = append(rules, rule)
	}

	if dto.NewCodeCoverage != nil {
		rule, err := buildNewCodeCoverageRule(*dto.NewCodeCoverage)
		if err != nil {
			return gatepolicy.Policy{}, fmt.Errorf("new_code_coverage: %w", err)
		}
		rules = append(rules, rule)
	}

	if dto.Violations != nil {
		rule, err := buildViolationsRule(*dto.Violations)
		if err != nil {
			return gatepolicy.Policy{}, fmt.Errorf("violations: %w", err)
		}
		rules = append(rules, rule)
	}

	if dto.License != nil {
		rule, err := buildLicenseRule(*dto.License)
		if err != nil {
			return gatepolicy.Policy{}, fmt.Errorf("license: %w", err)
		}
		rules = append(rules, rule)
	}

	return gatepolicy.NewPolicy(rules)
}

func newRule(subtype, strategy string, opts ...gatepolicy.RuleOption) (gatepolicy.Rule, error) {
	rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
	if err != nil {
		return gatepolicy.Rule{}, fmt.Errorf("new rule: %w", err)
	}
	return rule, nil
}

func buildFindingsRule(dto findingsRuleDTO) (gatepolicy.Rule, error) {
	var opts []gatepolicy.RuleOption
	strategy := gatepolicy.StrategyZeroTolerance
	if dto.MaxError != nil || dto.MaxWarning != nil || dto.MaxNote != nil {
		strategy = gatepolicy.StrategyCountBySeverity
		opts = append(opts,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, float64(valueOrZero(dto.MaxError))),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, float64(valueOrZero(dto.MaxWarning))),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, float64(valueOrZero(dto.MaxNote))),
		)
	}
	if dto.MinResolved != nil {
		opts = append(opts, gatepolicy.WithMinResolved(*dto.MinResolved))
	}
	return newRule(evidence.SubtypeCodeQuality.String(), strategy, opts...)
}

func buildCoverageRule(dto coverageRuleDTO) (gatepolicy.Rule, error) {
	opts := []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMin, dto.Min)}
	if dto.MinDelta != nil {
		opts = append(opts, gatepolicy.WithMinDelta(*dto.MinDelta))
	}
	return newRule(evidence.SubtypeCoverage.String(), gatepolicy.StrategyMinPercentage, opts...)
}

func buildNewCodeCoverageRule(dto newCodeCoverageRuleDTO) (gatepolicy.Rule, error) {
	return newRule(
		evidence.SubtypeNewCodeCoverage.String(),
		gatepolicy.StrategyMinNewCodeCoverage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, dto.Min),
	)
}

func buildViolationsRule(dto violationsRuleDTO) (gatepolicy.Rule, error) {
	opts := []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMax, float64(dto.Max))}
	if dto.MinResolved != nil {
		opts = append(opts, gatepolicy.WithMinResolved(*dto.MinResolved))
	}
	return newRule(evidence.SubtypeArchitecture.String(), gatepolicy.StrategyMaxViolations, opts...)
}

func buildLicenseRule(dto licenseRuleDTO) (gatepolicy.Rule, error) {
	return newRule(
		evidence.SubtypeLicense.String(),
		gatepolicy.StrategyForbiddenList,
		gatepolicy.WithForbidden(dto.Forbidden),
	)
}

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	var builder strings.Builder
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			builder.WriteRune(c)
		}
	}
	return strings.Trim(builder.String(), "-")
}

func valueOrZero(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

var errFindingsSourceRemoved = errors.New("findings_source was removed: gavel always runs its own aspects (see docs/configuration.md#bridges)")
