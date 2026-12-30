package gavelconfig

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/yamldocument"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
)

func ParseFile(path string) (declaration.Declaration, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %s: %w", ErrReadConfig, path, err)
	}
	return Parse(data)
}

func Parse(data []byte) (declaration.Declaration, error) {
	if err := yamldocument.RefuseTokens(data, "server.token"); err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loaddeclaration.ErrInvalidDeclaration, err)
	}
	var dto configDTO
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&dto); err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loaddeclaration.ErrInvalidDeclaration, yamldocument.Describe(err))
	}
	if err := yamldocument.RefuseMore(decoder); err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loaddeclaration.ErrInvalidDeclaration, err)
	}
	if err := refuseFractionalLimits(data); err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loaddeclaration.ErrInvalidDeclaration, err)
	}
	if err := noteWrittenGates(data, &dto); err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loaddeclaration.ErrInvalidDeclaration, err)
	}
	parts, err := mapToDomain(dto)
	if err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loaddeclaration.ErrInvalidDeclaration, err)
	}
	declared, err := declaration.New(parts.name, parts.projects, parts.workspace)
	if err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loaddeclaration.ErrInvalidDeclaration, err)
	}
	return declared, nil
}

type declarationParts struct {
	name      gavelspacevo.GavelspaceID
	projects  declaredproject.Projects
	workspace workspace.Workspace
}

func mapToDomain(dto configDTO) (declarationParts, error) {
	declarationName, err := gavelspacevo.NewGavelspaceID(dto.Name)
	if err != nil {
		return declarationParts{}, fmt.Errorf("name: %w", err)
	}

	projects := declaredproject.Projects{}
	for index, pdto := range dto.Projects {
		project, err := buildProject(pdto, dto.DefaultBranch)
		if err != nil {
			return declarationParts{}, fmt.Errorf("projects[%d] %q: %w", index, pdto.Name, err)
		}
		projects, err = projects.Add(project)
		if err != nil {
			return declarationParts{}, fmt.Errorf("projects[%d] %q: %w", index, pdto.Name, err)
		}
	}

	if dto.RemovedFindingsSource.Kind != 0 {
		return declarationParts{}, errFindingsSourceRemoved
	}

	server, err := valueobjects.NewServerConfig(dto.Server.URL, dto.Server.Token)
	if err != nil {
		return declarationParts{}, fmt.Errorf("server: %w", err)
	}
	workspaceDeclared, err := workspace.New(server, dto.BazelConfig)
	if err != nil {
		return declarationParts{}, fmt.Errorf("bazel_config: %w", err)
	}

	return declarationParts{name: declarationName, projects: projects, workspace: workspaceDeclared}, nil
}

func buildProject(dto projectDTO, defaultBranch *string) (declaredproject.Project, error) {
	pattern, err := projectvo.NewTargetPattern(dto.Pattern)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("pattern: %w", err)
	}

	languages, selection := buildTooling(dto.Tooling)
	bridges, err := buildBridges(dto.Bridges)
	if err != nil {
		return declaredproject.Project{}, err
	}

	var excludes []projectvo.TargetPattern
	if len(dto.Exclude) > 0 {
		excludes, err = buildExcludes(dto.Exclude)
		if err != nil {
			return declaredproject.Project{}, fmt.Errorf("exclude: %w", err)
		}
	}
	scope, err := projectvo.NewScope(pattern, excludes)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("exclude: %w", err)
	}
	coverage, err := buildCoverageOptions(dto.CoverageOptions)
	if err != nil {
		return declaredproject.Project{}, err
	}
	plan, err := analysisplan.NewPlan(scope, selection, bridges, coverage)
	if err != nil {
		return declaredproject.Project{}, planError(err)
	}

	var opts []declaredproject.Option
	if defaultBranch != nil {
		opts = append(opts, declaredproject.FollowingBranch(*defaultBranch))
	}
	if dto.GateWritten {
		opts = append(opts, declaredproject.GateWritten())
	}
	project, err := declaredproject.New(dto.Name, pattern, languages, buildGate(dto.Gate), plan, opts...)
	var emptyGate declaredproject.EmptyGateError
	switch {
	case errors.As(err, &emptyGate):
		return declaredproject.Project{}, emptyGate
	case err != nil:
		return declaredproject.Project{}, fmt.Errorf("declare project: %w", err)
	}
	return project, nil
}

func planError(err error) error {
	var withoutTools analysisplan.LanguageWithoutToolsError
	var twice analysisplan.ToolListedTwiceError
	if errors.As(err, &withoutTools) || errors.As(err, &twice) {
		return fmt.Errorf("tooling: %w", err)
	}
	return fmt.Errorf("bridges[]: %w", err)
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

func buildTooling(tooling map[string][]string) ([]string, map[string][]string) {
	names := make([]string, 0, len(tooling))
	for name := range tooling {
		names = append(names, name)
	}
	sort.Strings(names)

	languages := make([]string, 0, len(names))
	selection := make(map[string][]string, len(names))
	for _, name := range names {
		if name != catalog.CommonTooling {
			languages = append(languages, name)
		}
		selection[name] = tooling[name]
	}
	return languages, selection
}

func buildGate(dto qualityGateDTO) []declaredproject.GateRule {
	var rules []declaredproject.GateRule
	if dto.Findings != nil {
		rules = append(rules, declaredproject.FindingsRule(dto.Findings.MaxError, dto.Findings.MaxWarning, dto.Findings.MaxNote, dto.Findings.MinResolved))
	}
	if dto.Coverage != nil {
		rules = append(rules, declaredproject.CoverageRule(dto.Coverage.Min, dto.Coverage.MinDelta))
	}
	if dto.NewCodeCoverage != nil {
		rules = append(rules, declaredproject.NewCodeCoverageRule(dto.NewCodeCoverage.Min))
	}
	if dto.Violations != nil {
		rules = append(rules, declaredproject.ViolationsRule(dto.Violations.Max, dto.Violations.MinResolved))
	}
	if dto.License != nil {
		rules = append(rules, declaredproject.LicenseRule(dto.License.Forbidden))
	}
	return rules
}

var errFindingsSourceRemoved = errors.New("findings_source was removed: gavel always runs its own aspects (see docs/configuration.md#bridges)")
