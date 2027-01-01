package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
)

const (
	dirPermission  = 0o755
	filePermission = 0o644
)

var (
	selfModuleRe      = regexp.MustCompile(`module\s*\(\s*name\s*=\s*["']gavel(_tools)?["']`)
	depVersionValueRe = regexp.MustCompile(`(\bversion\s*=\s*["'])[^"']*(["'])`)
)

func (i *Installer) Install(workspace string, selection map[string][]string, bridges ...loaddeclaration.BridgeView) (map[string]bool, error) {
	staged, modified, err := i.plan(workspace, selection, bridges)
	if err != nil {
		return nil, err
	}
	if err := staged.refuseWhatCannotBeWritten(); err != nil {
		return nil, err
	}
	if err := staged.write(); err != nil {
		return nil, err
	}
	return modified, nil
}

func (i *Installer) Check(workspace string, selection map[string][]string, bridges ...loaddeclaration.BridgeView) error {
	staged, _, err := i.plan(workspace, selection, bridges)
	if err != nil {
		return err
	}
	return staged.refuseWhatCannotBeWritten()
}

func (i *Installer) plan(workspace string, selection map[string][]string, bridges []loaddeclaration.BridgeView) (*staging, map[string]bool, error) {
	declared := distinctBridges(bridges)

	modified := make(map[string]bool)
	staged := newStaging(workspace)

	declarations, err := moduledeps.Declarations(workspace)
	if err != nil {
		return nil, nil, fmt.Errorf("read the declared dependencies: %w", err)
	}
	deps := make(catalog.Deps, len(declarations))
	for module := range declarations {
		deps[module] = true
	}

	bazelrcMod, err := i.installBazelrc(staged, selection, declared, deps)
	if err != nil {
		return nil, nil, fmt.Errorf("install bazelrc: %w", err)
	}
	for k, v := range bazelrcMod {
		modified[k] = v
	}

	moduleMod, err := i.installModule(staged, selection, declarations)
	if err != nil {
		return nil, nil, fmt.Errorf("install module: %w", err)
	}
	for k, v := range moduleMod {
		modified[k] = v
	}

	buildChanged, err := installLintConfigFilegroup(staged)
	if err != nil {
		return nil, nil, fmt.Errorf("install lint config filegroup: %w", err)
	}
	if buildChanged {
		modified[filepath.Base(rootBuildFile(workspace))] = true
	}

	return staged, modified, nil
}

func (i *Installer) Writes(workspace string) []string {
	return []string{gavelDir, GavelBazelrc, GavelModule, ".bazelrc", "MODULE.bazel", filepath.Base(rootBuildFile(workspace))}
}

func (i *Installer) installBazelrc(staged *staging, selection map[string][]string, bridges []loaddeclaration.BridgeView, deps catalog.Deps) (map[string]bool, error) {
	block, err := renderTemplate(bazelrcTmpl, toBazelrcData(selection, bridges, deps))
	if err != nil {
		return nil, err
	}

	staged.put(GavelBazelrc, []byte(block))

	registryChanged, err := ensureRegistryLines(staged)
	if err != nil {
		return nil, err
	}

	includeChanged, err := ensureIncludeLine(staged, ".bazelrc", bazelrcInclude, importsGavelBazelrc)
	if err != nil {
		return nil, err
	}

	return map[string]bool{
		GavelBazelrc: true,
		".bazelrc":   registryChanged || includeChanged,
	}, nil
}

func (i *Installer) installModule(staged *staging, selection map[string][]string, declarations map[string][]string) (map[string]bool, error) {
	data := moduleData{Version: gavelToolsVersion, Modules: modulesToWrite(selection, declarations)}
	block, err := renderTemplate(moduleTmpl, data)
	if err != nil {
		return nil, err
	}

	staged.put(GavelModule, []byte(block))

	moduleChanged := false
	if !isSelfModule(staged.root) && !declaredOutside(declarations, "gavel_tools", GavelModule, "MODULE.bazel") {
		changed, err := ensureGavelToolsDep(staged, slices.Contains(declarations["gavel_tools"], "MODULE.bazel"))
		if err != nil {
			return nil, err
		}
		moduleChanged = changed
	}

	changed, err := ensureIncludeLine(staged, "MODULE.bazel", moduleInclude, includesLine(moduleInclude))
	if err != nil {
		return nil, err
	}
	moduleChanged = moduleChanged || changed

	return map[string]bool{
		GavelModule:    true,
		"MODULE.bazel": moduleChanged,
	}, nil
}

func modulesToWrite(selection map[string][]string, declarations map[string][]string) []string {
	deps := make(catalog.Deps, len(declarations))
	for module := range declarations {
		deps[module] = true
	}
	modules := toModuleData(selection, deps).Modules
	return slices.DeleteFunc(modules, func(module string) bool {
		return declaredOutside(declarations, module, GavelModule)
	})
}

func declaredOutside(declarations map[string][]string, module string, files ...string) bool {
	return slices.ContainsFunc(declarations[module], func(file string) bool { return !slices.Contains(files, file) })
}

func isSelfModule(root string) bool {
	data, err := os.ReadFile(filepath.Join(root, "MODULE.bazel"))
	if err != nil {
		return false
	}
	return selfModuleRe.Match(data)
}

const lintConfigFilegroup = `filegroup(
    name = "gavel_lint_config",
    srcs = glob(
        [
            ".golangci.yml",
            ".golangci.yaml",
            "ruff.toml",
            "pyproject.toml",
            ".bandit",
            "clippy.toml",
            ".clippy.toml",
            "eslint.config.*",
            ".eslintrc.*",
            ".gavel/architecture.yml",
        ],
        allow_empty = True,
    ),
    visibility = ["//visibility:public"],
)`

func rootBuildFile(root string) string {
	bazelStyle := filepath.Join(root, "BUILD.bazel")
	if _, err := os.Stat(bazelStyle); err == nil {
		return bazelStyle
	}
	if _, err := os.Stat(filepath.Join(root, "BUILD")); err == nil {
		return filepath.Join(root, "BUILD")
	}
	return bazelStyle
}

func installLintConfigFilegroup(staged *staging) (bool, error) {
	path := rootBuildFile(staged.root)
	relative := filepath.Base(path)
	existing, err := staged.read(relative)
	if err != nil {
		return false, err
	}

	declared, err := lintConfigDeclared(staged.root)
	if err != nil {
		return false, err
	}
	if declared {
		return false, nil
	}

	var builder strings.Builder
	content := string(existing)
	if content != "" {
		builder.WriteString(strings.TrimRight(content, "\n"))
		builder.WriteString("\n\n")
	}
	builder.WriteString(lintConfigFilegroup)
	builder.WriteString("\n")

	staged.put(relative, []byte(builder.String()))
	return true, nil
}

const (
	gavelRegistryLine = "common --registry=" + gavelRegistryURL
	bcrRegistryLine   = "common --registry=" + bcrRegistryURL
	registryLineCount = 2
)

func ensureRegistryLines(staged *staging) (bool, error) {
	root := staged.root
	existing, err := staged.read(".bazelrc")
	if err != nil {
		return false, err
	}
	content := string(existing)

	missing := make([]string, 0, registryLineCount)
	bcrDeclared, err := registryDeclared(root, bcrRegistryURL)
	if err != nil {
		return false, fmt.Errorf("find out if the registry of bazel central is set: %w", err)
	}
	if !bcrDeclared {
		missing = append(missing, bcrRegistryLine)
	}
	gavelDeclared, err := registryDeclared(root, gavelRegistryURL)
	if err != nil {
		return false, fmt.Errorf("find out if the registry of gavel is set: %w", err)
	}
	if !gavelDeclared {
		missing = append(missing, gavelRegistryLine)
	}
	if len(missing) == 0 {
		return false, nil
	}

	var builder strings.Builder
	if content != "" {
		builder.WriteString(strings.TrimRight(content, "\n"))
		builder.WriteString("\n")
	}
	for _, line := range missing {
		builder.WriteString(line)
		builder.WriteString("\n")
	}

	staged.put(".bazelrc", []byte(builder.String()))
	return true, nil
}

func ensureGavelToolsDep(staged *staging, declared bool) (bool, error) {
	if !declared {
		return ensureIncludeLine(staged, "MODULE.bazel", gavelDepLine, includesLine(gavelDepLine))
	}
	existing, err := staged.read("MODULE.bazel")
	if err != nil {
		return false, err
	}

	source := string(existing)
	var updated strings.Builder
	copied := 0
	for _, dep := range moduledeps.Locate(source) {
		if dep.Name != "gavel_tools" {
			continue
		}
		span := depVersionValueRe.FindStringSubmatchIndex(dep.Code)
		if span == nil {
			continue
		}
		updated.WriteString(source[copied : dep.Start+span[3]])
		updated.WriteString(gavelToolsVersion)
		copied = dep.Start + span[4]
	}
	updated.WriteString(source[copied:])
	if updated.String() == source {
		return false, nil
	}
	staged.put("MODULE.bazel", []byte(updated.String()))
	return true, nil
}

func ensureIncludeLine(staged *staging, filename, line string, present func(string) bool) (bool, error) {
	existing, err := staged.read(filename)
	if err != nil {
		return false, err
	}

	content := string(existing)
	if present(content) {
		return false, nil
	}

	var builder strings.Builder
	if content != "" {
		builder.WriteString(strings.TrimRight(content, "\n"))
		builder.WriteString("\n\n")
	}
	builder.WriteString(line)
	builder.WriteString("\n")

	staged.put(filename, []byte(builder.String()))
	return true, nil
}
