package declaration

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

type Declaration struct {
	name      gavelspacevo.GavelspaceID
	projects  declaredproject.Projects
	workspace workspace.Workspace
}

func New(name gavelspacevo.GavelspaceID, projects declaredproject.Projects, declared workspace.Workspace) (Declaration, error) {
	list := projects.List()
	if len(list) == 0 {
		return Declaration{}, fmt.Errorf("%w: must define at least one project", ErrInvalidDeclaration)
	}
	if err := agreeOnBridges(list); err != nil {
		return Declaration{}, err
	}
	return Declaration{name: name, projects: projects, workspace: declared}, nil
}

func agreeOnBridges(projects []declaredproject.Project) error {
	byName := make(map[string]analysisplan.Bridge)
	for _, project := range projects {
		for _, bridge := range project.Plan().Bridges() {
			seen, declared := byName[bridge.Name()]
			if !declared {
				byName[bridge.Name()] = bridge
				continue
			}
			if seen.Aspect() != bridge.Aspect() || !slices.Equal(seen.BuildFlags(), bridge.BuildFlags()) {
				return fmt.Errorf("%w: bridge %q is declared with different aspects or build_flags in different projects; give them distinct names", ErrInvalidDeclaration, bridge.Name())
			}
		}
	}
	return nil
}

func (d Declaration) Name() gavelspacevo.GavelspaceID { return d.name }

func (d Declaration) Projects() declaredproject.Projects { return d.projects }

func (d Declaration) Workspace() workspace.Workspace { return d.workspace }

func (d Declaration) Only(project string) (Declaration, bool) {
	for _, declared := range d.projects.List() {
		if declared.Name() != project {
			continue
		}
		only, err := declaredproject.Projects{}.Add(declared)
		if err != nil {
			return Declaration{}, false
		}
		d.projects = only
		return d, true
	}
	return Declaration{}, false
}

func (d Declaration) GovernedBy(policy archpolicy.Policy) Declaration {
	d.workspace = d.workspace.GovernedBy(policy)
	return d
}

func (d Declaration) Selection() map[string][]string {
	merged := make(map[string][]string)
	for _, project := range d.projects.List() {
		for language, tools := range project.Plan().Selection() {
			if _, present := merged[language]; !present {
				merged[language] = []string{}
			}
			for _, tool := range tools {
				if !slices.Contains(merged[language], tool) {
					merged[language] = append(merged[language], tool)
				}
			}
		}
	}
	return merged
}

func (d Declaration) NeedingArchitecture() ArchitectureNeed {
	var need ArchitectureNeed
	for _, project := range d.projects.List() {
		selecting := false
		for language, tools := range project.Plan().Selection() {
			reading := analysisplan.Tools(tools).ReadingArchitectureFile()
			if len(reading) == 0 {
				continue
			}
			selecting = true
			need.languages = appendOnce(need.languages, language)
			for _, tool := range reading {
				need.tools = appendOnce(need.tools, tool)
			}
		}
		if selecting {
			need.projects = append(need.projects, project.Name())
		}
	}
	slices.Sort(need.tools)
	slices.Sort(need.languages)
	return need
}

func (d Declaration) LackingArchitecture() (ArchitectureNeed, bool) {
	if _, governed := d.workspace.Architecture(); governed {
		return ArchitectureNeed{}, false
	}
	need := d.NeedingArchitecture()
	return need, !need.IsEmpty()
}

func appendOnce(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}
