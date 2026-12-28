package gavelconfig

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectlanguage "github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

func ParseFile(path string) (declaration.Declaration, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %s: %w", ErrReadConfig, path, err)
	}
	return Parse(data)
}

func Parse(data []byte) (declaration.Declaration, error) {
	var dto configDTO
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&dto); err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loadgavelspace.ErrInvalidDeclaration, err)
	}
	if err := noteWrittenGates(data, &dto); err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loadgavelspace.ErrInvalidDeclaration, err)
	}
	parts, err := mapToDomain(dto)
	if err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loadgavelspace.ErrInvalidDeclaration, err)
	}
	declared, err := declaration.New(parts.name, parts.projects, parts.workspace)
	if err != nil {
		return declaration.Declaration{}, fmt.Errorf("%w: %w", loadgavelspace.ErrInvalidDeclaration, err)
	}
	return declared, nil
}

type declarationParts struct {
	name      gavelspacevo.GavelspaceID
	projects  declaredproject.Projects
	workspace workspace.Workspace
}

func mapToDomain(dto configDTO) (declarationParts, error) {
	gavelspaceID, err := gavelspacevo.NewGavelspaceID(dto.Name)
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

	server, err := gavelspacevo.NewServerConfig(dto.Server.URL, dto.Server.Token)
	if err != nil {
		return declarationParts{}, fmt.Errorf("server: %w", err)
	}
	workspaceDeclared, err := workspace.New(server, dto.BazelConfig)
	if err != nil {
		return declarationParts{}, fmt.Errorf("bazel_config: %w", err)
	}

	return declarationParts{name: gavelspaceID, projects: projects, workspace: workspaceDeclared}, nil
}

func buildProject(dto projectDTO, defaultBranch *string) (declaredproject.Project, error) {
	pattern, err := projectvo.NewTargetPattern(dto.Pattern)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("pattern: %w", err)
	}

	languages, selection, err := buildTooling(dto.Tooling)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("tooling: %w", err)
	}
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
		return declaredproject.Project{}, fmt.Errorf("bridges[]: %w", err)
	}

	var opts []declaredproject.Option
	if defaultBranch != nil {
		opts = append(opts, declaredproject.FollowingBranch(*defaultBranch))
	}
	gate := buildGate(dto.Gate)
	if dto.GateWritten && len(gate) == 0 {
		return declaredproject.Project{}, errEmptyGate
	}
	project, err := declaredproject.New(dto.Name, pattern, languages, gate, plan, opts...)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("declare project: %w", err)
	}
	return project, nil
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

func buildTooling(tooling map[string][]string) ([]string, map[string][]string, error) {
	names := make([]string, 0, len(tooling))
	for name := range tooling {
		names = append(names, name)
	}
	sort.Strings(names)

	languages := make([]string, 0, len(names))
	selection := make(map[string][]string, len(names))
	for _, name := range names {
		tools := tooling[name]
		if len(tools) == 0 {
			return nil, nil, fmt.Errorf("language %q must list at least one tool", name)
		}
		if err := requireKnownTools(name, tools); err != nil {
			return nil, nil, err
		}
		if name != catalog.CommonTooling {
			languages = append(languages, name)
		}
		selection[name] = tools
	}
	return languages, selection, nil
}

func refusedByProjectContext(language string) bool {
	_, err := projectlanguage.NewLanguage(language)
	return err != nil
}

func requireKnownTools(language string, tools []string) error {
	if refusedByProjectContext(language) {
		return nil
	}
	known := catalog.ToolNamesForLanguage(language)
	for _, tool := range tools {
		if slices.Contains(known, tool) {
			continue
		}
		if len(known) == 0 {
			if lowercase := strings.ToLower(strings.TrimSpace(language)); len(catalog.ToolNamesForLanguage(lowercase)) > 0 {
				return fmt.Errorf("language %q: unknown tool %q (languages are written in lowercase: %q)", language, tool, lowercase)
			}
			return fmt.Errorf("language %q: unknown tool %q (no tools are known for this language)", language, tool)
		}
		return fmt.Errorf("language %q: unknown tool %q (known: %s)", language, tool, strings.Join(known, ", "))
	}
	return nil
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

var errEmptyGate = errors.New("quality_gate: has no rules: list the rules of the gate or remove quality_gate")

var errFindingsSourceRemoved = errors.New("findings_source was removed: gavel always runs its own aspects (see docs/configuration.md#bridges)")
