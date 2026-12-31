package installer

import (
	"bytes"
	_ "embed"
	"fmt"
	"slices"
	"sort"
	"text/template"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
)

//go:embed bazelrc.tmpl
var bazelrcTmplStr string

//go:embed module.bazel.tmpl
var moduleTmplStr string

var bazelrcTmpl = template.Must(template.New("bazelrc").Parse(bazelrcTmplStr))
var moduleTmpl = template.Must(template.New("module.bazel").Parse(moduleTmplStr))

const gavelDir = ".gavel"
const bazelrcInclude = "try-import %workspace%/.gavel/gavel.bazelrc"
const moduleInclude = `include("//:.gavel/gavel.MODULE.bazel")`

const GavelBazelrc = ".gavel/gavel.bazelrc"
const GavelModule = ".gavel/gavel.MODULE.bazel"
const gavelToolsVersion = "0.14.0"
const gavelDepLine = `bazel_dep(name = "gavel_tools", version = "` + gavelToolsVersion + `")`

type Installer struct{}

func NewInstaller() *Installer {
	return &Installer{}
}

func (i *Installer) Catalog(selection map[string][]string) []string {
	var names []string
	for _, language := range orderedLanguages(selection) {
		for _, tool := range orderedTools(language) {
			if !slices.Contains(selection[language], tool) {
				continue
			}
			if aspect, found := catalog.AspectFor(language, tool, nil); found {
				names = append(names, aspect.Name)
			}
		}
	}
	return names
}

func (i *Installer) ModulesFor(workspace string, selection map[string][]string) ([]string, error) {
	declarations, err := moduledeps.Declarations(workspace)
	if err != nil {
		return nil, fmt.Errorf("read the declared dependencies: %w", err)
	}
	return modulesToWrite(selection, declarations), nil
}

func (i *Installer) Languages() []string {
	return catalog.Languages()
}

func (i *Installer) ToolsForLanguage(language string) []string {
	return catalog.ToolNamesForLanguage(language)
}

type bazelrcEntry struct {
	Config string
	Aspect string
	Flags  []string
}

type bazelrcData struct {
	Groups [][]bazelrcEntry
}

var legacyLanguageOrder = []string{"go", "java", "python", "typescript", "rust"}

var legacyConfigNames = map[string]string{
	"go/golangci-lint":  "gavel",
	"typescript/eslint": "gavel-typescript",
}

var legacyToolOrder = map[string][]string{
	"python": {"pycompile", "ruff", "bandit", catalog.ArchitectureTool},
}

func orderedTools(language string) []string {
	tools := slices.Clone(catalog.ToolNamesForLanguage(language))
	legacy := legacyToolOrder[language]
	position := func(tool string) int {
		if index := slices.Index(legacy, tool); index >= 0 {
			return index
		}
		return len(legacy)
	}
	slices.SortStableFunc(tools, func(a, b string) int { return position(a) - position(b) })
	return tools
}

func configNameOf(language, tool string) string {
	if name, legacy := legacyConfigNames[language+"/"+tool]; legacy {
		return name
	}
	if language == catalog.CommonTooling {
		return "gavel-" + tool
	}
	return "gavel-" + language + "-" + tool
}

func orderedLanguages(selected map[string][]string) []string {
	var ordered []string
	for _, language := range legacyLanguageOrder {
		if _, present := selected[language]; present {
			ordered = append(ordered, language)
		}
	}
	for _, language := range catalog.Languages() {
		if _, present := selected[language]; present && !slices.Contains(legacyLanguageOrder, language) {
			ordered = append(ordered, language)
		}
	}
	if _, present := selected[catalog.CommonTooling]; present {
		ordered = append(ordered, catalog.CommonTooling)
	}
	return ordered
}

type moduleData struct {
	Version string
	Modules []string
}

func toBazelrcData(selection map[string][]string, bridges []loaddeclaration.BridgeView, deps catalog.Deps) bazelrcData {
	var data bazelrcData
	for _, language := range orderedLanguages(selection) {
		var group []bazelrcEntry
		for _, tool := range orderedTools(language) {
			if !slices.Contains(selection[language], tool) {
				continue
			}
			aspect, found := catalog.AspectFor(language, tool, deps)
			if !found {
				continue
			}
			group = append(group, bazelrcEntry{Config: configNameOf(language, tool), Aspect: aspect.Path, Flags: aspect.BuildFlags})
		}
		if len(group) > 0 {
			data.Groups = append(data.Groups, group)
		}
	}
	bridged := make([]bazelrcEntry, 0, len(bridges))
	for _, bridge := range bridges {
		bridged = append(bridged, bazelrcEntry{Config: "gavel-bridge-" + bridge.Name, Aspect: bridge.Aspect, Flags: bridge.BuildFlags})
	}
	if len(bridged) > 0 {
		data.Groups = append(data.Groups, bridged)
	}
	return data
}

func toModuleData(selection map[string][]string, deps catalog.Deps) moduleData {
	seen := make(map[string]bool)
	var modules []string
	for _, language := range orderedLanguages(selection) {
		for _, tool := range selection[language] {
			aspect, found := catalog.AspectFor(language, tool, deps)
			if !found || aspect.Module == catalog.CoreModule || seen[aspect.Module] {
				continue
			}
			seen[aspect.Module] = true
			modules = append(modules, aspect.Module)
		}
	}
	sort.Strings(modules)
	return moduleData{Version: gavelToolsVersion, Modules: modules}
}

func renderTemplate(tmpl *template.Template, data any) (string, error) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("render template %s: %w", tmpl.Name(), err)
	}
	return buf.String(), nil
}

func distinctBridges(bridges []loaddeclaration.BridgeView) []loaddeclaration.BridgeView {
	var distinct []loaddeclaration.BridgeView
	for _, bridge := range bridges {
		if !slices.ContainsFunc(distinct, func(seen loaddeclaration.BridgeView) bool { return seen.Name == bridge.Name }) {
			distinct = append(distinct, bridge)
		}
	}
	return distinct
}
