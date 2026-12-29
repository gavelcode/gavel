package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
)

func (i *Installer) VerifyStructure(workspacePath string, selection map[string][]string) ([]string, error) {
	return verifyStructure(workspacePath, selection, true), nil
}

func (i *Installer) VerifyStructureWithoutTooling(workspacePath string) ([]string, error) {
	return verifyStructure(workspacePath, nil, false), nil
}

type StructureOnly struct{}

func (i *Installer) WithoutTooling() StructureOnly {
	return StructureOnly{}
}

func (s StructureOnly) VerifyStructure(workspacePath string) ([]string, error) {
	return verifyFiles(workspacePath), nil
}

func (s StructureOnly) VerifyTooling(workspacePath string, selection map[string][]string) ([]string, error) {
	if _, err := os.Stat(filepath.Join(workspacePath, "MODULE.bazel")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("read MODULE.bazel to know the declared dependencies: %w", err)
	}
	deps, err := moduledeps.Detect(workspacePath)
	if err != nil {
		return nil, fmt.Errorf("read the declared dependencies: %w", err)
	}
	return undeclaredToolModules(selection, catalog.Deps(deps)), nil
}

func verifyStructure(workspacePath string, selection map[string][]string, toolingKnown bool) []string {
	issues := verifyFiles(workspacePath)
	if !hasIssue(issues, ".bazelrc") {
		issues = append(issues, missingRegistries(workspacePath)...)
	}
	if _, err := os.Stat(filepath.Join(workspacePath, "MODULE.bazel")); err == nil {
		issues = append(issues, missingModules(workspacePath, selection, toolingKnown)...)
	}
	return issues
}

func hasIssue(issues []string, prefix string) bool {
	for _, issue := range issues {
		if strings.HasPrefix(issue, prefix+" not found") || strings.HasPrefix(issue, prefix+" missing") || strings.HasPrefix(issue, "read "+prefix) {
			return true
		}
	}
	return false
}

func verifyFiles(workspacePath string) []string {
	var issues []string

	for _, file := range []string{GavelBazelrc, GavelModule} {
		path := filepath.Join(workspacePath, file)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			issues = append(issues, fmt.Sprintf("%s not found", file))
		}
	}

	if err := verifyIncludeLine(workspacePath, ".bazelrc", bazelrcInclude, importsGavelBazelrc); err != nil {
		issues = append(issues, err.Error())
	}

	if err := verifyIncludeLine(workspacePath, "MODULE.bazel", moduleInclude, includesLine(moduleInclude)); err != nil {
		issues = append(issues, err.Error())
	}

	return append(issues, lintConfigIssue(workspacePath)...)
}

func missingRegistries(workspacePath string) []string {
	for _, registry := range []string{gavelRegistryURL, bcrRegistryURL} {
		declared, err := registryDeclared(workspacePath, registry)
		if err != nil {
			return []string{fmt.Sprintf("the registries cannot be checked, because a .bazelrc cannot be read: %s", err)}
		}
		if !declared {
			return []string{registryIssue(registry)}
		}
	}
	return nil
}

func registryIssue(registry string) string {
	return fmt.Sprintf(".bazelrc does not set the registry %s (--registry, for always, common or build)", registry)
}

func missingModules(workspacePath string, selection map[string][]string, toolingKnown bool) []string {
	declarations, err := moduledeps.Declarations(workspacePath)
	if err != nil {
		return []string{fmt.Sprintf("the module files cannot be read, so the declared dependencies are unknown: %s", err)}
	}
	deps := make(catalog.Deps, len(declarations))
	for module := range declarations {
		deps[module] = true
	}
	repos, err := moduledeps.Repos(workspacePath)
	if err != nil {
		return []string{fmt.Sprintf("the module files cannot be read, so the declared dependencies are unknown: %s", err)}
	}
	issues := declaredTwice(repos)
	if !isSelfModule(workspacePath) && !deps["gavel_tools"] {
		issues = append(issues, fmt.Sprintf("MODULE.bazel does not declare bazel_dep(name = %q)", "gavel_tools"))
	}
	if !toolingKnown {
		return issues
	}
	return append(issues, undeclaredToolModules(selection, deps)...)
}

func undeclaredToolModules(selection map[string][]string, deps catalog.Deps) []string {
	var issues []string
	for _, module := range toModuleData(selection, deps).Modules {
		if !deps[module] {
			issues = append(issues, fmt.Sprintf("bazel_dep(name = %q) is declared neither in MODULE.bazel nor in %s, and the tooling needs it", module, GavelModule))
		}
	}
	return issues
}

func repairedByInit(files []string) bool {
	if len(files) < 2 {
		return false
	}
	return countOutsideGavelModule(files) <= 1
}

func countOutsideGavelModule(files []string) int {
	return len(files) - strings.Count(strings.Join(files, "\n")+"\n", GavelModule+"\n")
}

func declaredTwice(repos map[string][]moduledeps.Site) []string {
	var issues []string
	for _, repo := range repeatedRepos(repos) {
		if repairedByInit(filesOfSites(repos[repo])) {
			issues = append(issues, fmt.Sprintf("%s is declared twice in %s, and Bazel refuses a repo name declared twice (repo name %q)", declarationsOf(repos[repo]), filesOf(filesOfSites(repos[repo])), repo))
		}
	}
	return issues
}

func repeatedRepos(repos map[string][]moduledeps.Site) []string {
	var names []string
	for repo, where := range repos {
		if len(where) > 1 {
			names = append(names, repo)
		}
	}
	slices.Sort(names)
	return names
}

func filesOfSites(where []moduledeps.Site) []string {
	files := make([]string, 0, len(where))
	for _, site := range where {
		files = append(files, site.File)
	}
	return files
}

func declarationsOf(where []moduledeps.Site) string {
	var modules []string
	for _, site := range where {
		if !slices.Contains(modules, site.Module) {
			modules = append(modules, site.Module)
		}
	}
	for index, module := range modules {
		modules[index] = fmt.Sprintf("bazel_dep(name = %q)", module)
	}
	return strings.Join(modules, " and ")
}

func (i *Installer) VerifyByHand(workspacePath string) ([]string, error) {
	sites, err := moduledeps.Sites(workspacePath)
	if err != nil {
		return nil, fmt.Errorf("read the declared dependencies: %w", err)
	}
	repos, err := moduledeps.Repos(workspacePath)
	if err != nil {
		return nil, fmt.Errorf("read the declared dependencies: %w", err)
	}
	var issues []string
	for _, repo := range repeatedRepos(repos) {
		where := repos[repo]
		if repairedByInit(filesOfSites(where)) {
			continue
		}
		last := where[len(where)-1]
		issues = append(issues, fmt.Sprintf("%s is declared %d times under the repo name %q, in files that gavel init does not edit: take line %d of %s out, and keep one declaration", declarationsOf(where), len(where), repo, last.Line, last.File))
	}
	reference := referenceVersion(sites)
	for _, other := range declaredAtAnotherVersion(sites, reference) {
		issues = append(issues, fmt.Sprintf("bazel_dep(name = %q) is at %s in %s, and gavel_tools is at %s: gavel init does not touch what is declared by hand, so put them at one version", other.module, other.version, other.file, reference))
	}
	return issues, nil
}

func referenceVersion(sites map[string][]moduledeps.Site) string {
	reference := gavelToolsVersion
	for _, site := range sites["gavel_tools"] {
		if site.Version != "" {
			reference = site.Version
		}
	}
	return reference
}

type atAnotherVersion struct {
	module  string
	version string
	file    string
}

func declaredAtAnotherVersion(sites map[string][]moduledeps.Site, reference string) []atAnotherVersion {
	var others []atAnotherVersion
	for module, where := range sites {
		if !strings.HasPrefix(module, catalog.CoreModule+"_") {
			continue
		}
		for _, site := range where {
			if site.File != GavelModule && site.Version != "" && site.Version != reference {
				others = append(others, atAnotherVersion{module: module, version: site.Version, file: site.File})
			}
		}
	}
	slices.SortFunc(others, func(a, b atAnotherVersion) int { return strings.Compare(a.module+a.file, b.module+b.file) })
	return others
}

func (i *Installer) ModulesAtAnotherVersion(workspacePath string) ([]string, error) {
	sites, err := moduledeps.Sites(workspacePath)
	if err != nil {
		return nil, fmt.Errorf("read the declared dependencies: %w", err)
	}
	var described []string
	for _, other := range declaredAtAnotherVersion(sites, referenceVersion(sites)) {
		described = append(described, fmt.Sprintf("%s %s in %s", other.module, other.version, other.file))
	}
	return described, nil
}

func filesOf(files []string) string {
	distinct := slices.Compact(slices.Clone(files))
	if len(distinct) == 1 {
		return distinct[0]
	}
	return strings.Join(distinct[:len(distinct)-1], ", ") + " and " + distinct[len(distinct)-1]
}

func verifyIncludeLine(root, filename, line string, present func(string) bool) error {
	path := filepath.Join(root, filename)
	existing, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s not found", filename)
		}
		return fmt.Errorf("read %s: %w", filename, err)
	}

	if !present(string(existing)) {
		return fmt.Errorf("%s missing: %s", filename, line)
	}
	return nil
}
