package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
)

const (
	dirPermission  = 0o755
	filePermission = 0o644
)

var (
	selfModuleRe      = regexp.MustCompile(`module\s*\(\s*name\s*=\s*"gavel(_tools)?"`)
	bazelDepCallRe    = regexp.MustCompile(`(?m)^[ \t]*bazel_dep\s*\([^)]*\)`)
	gavelToolsNameRe  = regexp.MustCompile(`\bname\s*=\s*"gavel_tools"`)
	depVersionValueRe = regexp.MustCompile(`(\bversion\s*=\s*")[^"]*(")`)
)

func (i *Installer) Install(workspace string, tooling []string, bridges ...loadgavelspace.BridgeView) (map[string]bool, error) {
	declared := distinctBridges(bridges)

	modified := make(map[string]bool)

	if err := os.MkdirAll(filepath.Join(workspace, gavelDir), dirPermission); err != nil {
		return nil, fmt.Errorf("create %s directory: %w", gavelDir, err)
	}

	deps, err := moduledeps.Detect(workspace)
	if err != nil {
		return nil, fmt.Errorf("read the declared dependencies: %w", err)
	}

	bazelrcMod, err := i.installBazelrc(workspace, tooling, declared, deps)
	if err != nil {
		return nil, fmt.Errorf("install bazelrc: %w", err)
	}
	for k, v := range bazelrcMod {
		modified[k] = v
	}

	moduleMod, err := i.installModule(workspace, tooling, deps)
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

func (i *Installer) installBazelrc(root string, tooling []string, bridges []loadgavelspace.BridgeView, deps catalog.Deps) (map[string]bool, error) {
	block, err := renderTemplate(bazelrcTmpl, toBazelrcData(tooling, bridges, deps))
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

	includeChanged, err := ensureIncludeLine(root, ".bazelrc", bazelrcInclude)
	if err != nil {
		return nil, err
	}

	return map[string]bool{
		GavelBazelrc: true,
		".bazelrc":   registryChanged || includeChanged,
	}, nil
}

func (i *Installer) installModule(root string, tooling []string, deps catalog.Deps) (map[string]bool, error) {
	block, err := renderTemplate(moduleTmpl, toModuleData(tooling, deps))
	if err != nil {
		return nil, err
	}

	if err := os.WriteFile(filepath.Join(root, GavelModule), []byte(block), filePermission); err != nil {
		return nil, fmt.Errorf("write %s: %w", GavelModule, err)
	}

	moduleChanged := false
	if !isSelfModule(root) {
		changed, err := ensureGavelToolsDep(root)
		if err != nil {
			return nil, err
		}
		moduleChanged = changed
	}

	changed, err := ensureIncludeLine(root, "MODULE.bazel", moduleInclude)
	if err != nil {
		return nil, err
	}
	moduleChanged = moduleChanged || changed

	return map[string]bool{
		GavelModule:    true,
		"MODULE.bazel": moduleChanged,
	}, nil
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
	if !registryDeclared(root, bcrRegistryURL) {
		missing = append(missing, bcrRegistryLine)
	}
	if !registryDeclared(root, gavelRegistryURL) {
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

func ensureGavelToolsDep(root string) (bool, error) {
	path := filepath.Join(root, "MODULE.bazel")
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read MODULE.bazel: %w", err)
	}

	declared := false
	updated := bazelDepCallRe.ReplaceAllStringFunc(string(existing), func(call string) string {
		if !gavelToolsNameRe.MatchString(call) {
			return call
		}
		declared = true
		return depVersionValueRe.ReplaceAllString(call, "${1}"+gavelToolsVersion+"${2}")
	})

	if !declared {
		return ensureIncludeLine(root, "MODULE.bazel", gavelDepLine)
	}
	if updated == string(existing) {
		return false, nil
	}
	if err := os.WriteFile(path, []byte(updated), filePermission); err != nil {
		return false, fmt.Errorf("write MODULE.bazel: %w", err)
	}
	return true, nil
}

func ensureIncludeLine(root, filename, line string) (bool, error) {
	path := filepath.Join(root, filename)
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read %s: %w", filename, err)
	}

	content := string(existing)
	if hasLine(content, line) {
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
