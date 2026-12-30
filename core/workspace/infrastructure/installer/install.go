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
	declared := distinctBridges(bridges)

	modified := make(map[string]bool)

	if err := os.MkdirAll(filepath.Join(workspace, gavelDir), dirPermission); err != nil {
		return nil, fmt.Errorf("create %s directory: %w", gavelDir, err)
	}

	declarations, err := moduledeps.Declarations(workspace)
	if err != nil {
		return nil, fmt.Errorf("read the declared dependencies: %w", err)
	}
	deps := make(catalog.Deps, len(declarations))
	for module := range declarations {
		deps[module] = true
	}

	bazelrcMod, err := i.installBazelrc(workspace, selection, declared, deps)
	if err != nil {
		return nil, fmt.Errorf("install bazelrc: %w", err)
	}
	for k, v := range bazelrcMod {
		modified[k] = v
	}

	moduleMod, err := i.installModule(workspace, selection, declarations)
	if err != nil {
		return nil, fmt.Errorf("install module: %w", err)
	}
	for k, v := range moduleMod {
		modified[k] = v
	}

	buildChanged, err := installLintConfigFilegroup(workspace)
	if err != nil {
		return nil, fmt.Errorf("install lint config filegroup: %w", err)
	}
	if buildChanged {
		modified[filepath.Base(rootBuildFile(workspace))] = true
	}

	return modified, nil
}

func (i *Installer) Writes(workspace string) []string {
	return []string{gavelDir, GavelBazelrc, GavelModule, ".bazelrc", "MODULE.bazel", filepath.Base(rootBuildFile(workspace))}
}

func (i *Installer) installBazelrc(root string, selection map[string][]string, bridges []loaddeclaration.BridgeView, deps catalog.Deps) (map[string]bool, error) {
	block, err := renderTemplate(bazelrcTmpl, toBazelrcData(selection, bridges, deps))
	if err != nil {
		return nil, err
	}

	if err := os.WriteFile(filepath.Join(root, GavelBazelrc), []byte(block), filePermission); err != nil {
		return nil, fmt.Errorf("write %s: %w", GavelBazelrc, err)
	}

	registryChanged, err := ensureRegistryLines(root)
	if err != nil {
		return nil, err
	}

	includeChanged, err := ensureIncludeLine(root, ".bazelrc", bazelrcInclude, importsGavelBazelrc)
	if err != nil {
		return nil, err
	}

	return map[string]bool{
		GavelBazelrc: true,
		".bazelrc":   registryChanged || includeChanged,
	}, nil
}

func (i *Installer) installModule(root string, selection map[string][]string, declarations map[string][]string) (map[string]bool, error) {
	data := moduleData{Version: gavelToolsVersion, Modules: modulesToWrite(selection, declarations)}
	block, err := renderTemplate(moduleTmpl, data)
	if err != nil {
		return nil, err
	}

	if err := os.WriteFile(filepath.Join(root, GavelModule), []byte(block), filePermission); err != nil {
		return nil, fmt.Errorf("write %s: %w", GavelModule, err)
	}

	moduleChanged := false
	if !isSelfModule(root) && !declaredOutside(declarations, "gavel_tools", GavelModule, "MODULE.bazel") {
		changed, err := ensureGavelToolsDep(root, slices.Contains(declarations["gavel_tools"], "MODULE.bazel"))
		if err != nil {
			return nil, err
		}
		moduleChanged = changed
	}

	changed, err := ensureIncludeLine(root, "MODULE.bazel", moduleInclude, includesLine(moduleInclude))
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

func installLintConfigFilegroup(root string) (bool, error) {
	path := rootBuildFile(root)
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}

	declared, err := lintConfigDeclared(root)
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

	if err := os.WriteFile(path, []byte(builder.String()), filePermission); err != nil {
		return false, fmt.Errorf("write %s: %w", path, err)
	}
	return true, nil
}

const (
	gavelRegistryLine = "common --registry=" + gavelRegistryURL
	bcrRegistryLine   = "common --registry=" + bcrRegistryURL
	registryLineCount = 2
)

func ensureRegistryLines(root string) (bool, error) {
	path := filepath.Join(root, ".bazelrc")
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read .bazelrc: %w", err)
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

	if err := os.WriteFile(path, []byte(builder.String()), filePermission); err != nil {
		return false, fmt.Errorf("write %s: %w", path, err)
	}
	return true, nil
}

func ensureGavelToolsDep(root string, declared bool) (bool, error) {
	if !declared {
		return ensureIncludeLine(root, "MODULE.bazel", gavelDepLine, includesLine(gavelDepLine))
	}
	path := filepath.Join(root, "MODULE.bazel")
	existing, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("read MODULE.bazel: %w", err)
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
	if err := os.WriteFile(path, []byte(updated.String()), filePermission); err != nil {
		return false, fmt.Errorf("write MODULE.bazel: %w", err)
	}
	return true, nil
}

func ensureIncludeLine(root, filename, line string, present func(string) bool) (bool, error) {
	path := filepath.Join(root, filename)
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read %s: %w", filename, err)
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

	if err := os.WriteFile(path, []byte(builder.String()), filePermission); err != nil {
		return false, fmt.Errorf("write %s: %w", path, err)
	}
	return true, nil
}
