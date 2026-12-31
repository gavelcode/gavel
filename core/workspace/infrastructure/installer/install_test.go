package installer_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/infrastructure/installer"
)

const gavelDepLine = `bazel_dep(name = "gavel_tools", version = "0.14.0")`

const moduleIncludeLine = `include("//:.gavel/gavel.MODULE.bazel")`

const (
	gavelRegistryLine = "common --registry=https://raw.githubusercontent.com/gavelcode/registry/main/"
	bcrRegistryLine   = "common --registry=https://bcr.bazel.build"
)

func TestInstall_DownstreamRepo_InjectsBazelDep(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	module := readFile(t, filepath.Join(root, "MODULE.bazel"))
	assert.Contains(t, module, gavelDepLine,
		"downstream repos must depend on gavel via bazel_dep")
}

func TestInstall_GavelProjectSingleLine_DoesNotInjectBazelDep(t *testing.T) {
	root := setupWorkspace(t, `module(name = "gavel", version = "0.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	module := readFile(t, filepath.Join(root, "MODULE.bazel"))
	assert.NotContains(t, module, gavelDepLine,
		"gavel-project itself must not declare bazel_dep on its own module name")
}

func TestInstall_GavelProjectMultiLine_DoesNotInjectBazelDep(t *testing.T) {
	root := setupWorkspace(t, "module(\n    name = \"gavel\",\n    version = \"0.0.0\",\n)\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	module := readFile(t, filepath.Join(root, "MODULE.bazel"))
	assert.NotContains(t, module, gavelDepLine,
		"multi-line module() form must also be detected as self-module")
}

func TestInstall_GavelToolsProject_DoesNotInjectBazelDep(t *testing.T) {
	root := setupWorkspace(t, "module(\n    name = \"gavel_tools\",\n    version = \"0.1.0\",\n)\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	module := readFile(t, filepath.Join(root, "MODULE.bazel"))
	assert.NotContains(t, module, gavelDepLine,
		"gavel_tools itself must not declare a bazel_dep on its own module name")
}

func TestInstall_AnyShape_AlwaysAddsInclude(t *testing.T) {
	cases := []struct {
		name    string
		initial string
	}{
		{"downstream", `module(name = "consumer-app", version = "1.0.0")` + "\n"},
		{"self-single-line", `module(name = "gavel", version = "0.0.0")` + "\n"},
		{"self-multi-line", "module(\n    name = \"gavel\",\n    version = \"0.0.0\",\n)\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := setupWorkspace(t, tc.initial)

			_, err := installer.NewInstaller().Install(root, allOf("go"))
			require.NoError(t, err)

			module := readFile(t, filepath.Join(root, "MODULE.bazel"))
			assert.Contains(t, module, `include("//:.gavel/gavel.MODULE.bazel")`,
				"every workspace must include the generated gavel MODULE.bazel")
		})
	}
}

func TestInstall_AddsLintConfigFilegroup(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	build := readFile(t, filepath.Join(root, "BUILD.bazel"))
	assert.Contains(t, build, "gavel_lint_config")
	assert.Contains(t, build, ".golangci.yml")
	assert.Contains(t, build, ".gavel/architecture.yml")
}

func TestInstall_DoesNotDuplicateFilegroup(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	_, err = installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	build := readFile(t, filepath.Join(root, "BUILD.bazel"))
	assert.Equal(t, 1, strings.Count(build, "gavel_lint_config"),
		"filegroup must not be duplicated on repeated installs")
}

func TestInstall_ExistingRootBuild_AppendsWithoutShadowing(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	original := "config_setting(\n    name = \"fastbuild\",\n    values = {\"compilation_mode\": \"fastbuild\"},\n)\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "BUILD"), []byte(original), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	_, statErr := os.Stat(filepath.Join(root, "BUILD.bazel"))
	assert.True(t, os.IsNotExist(statErr), "must not create a BUILD.bazel that shadows the existing root BUILD")

	build := readFile(t, filepath.Join(root, "BUILD"))
	assert.Contains(t, build, "gavel_lint_config", "filegroup must land in the existing root BUILD")
	assert.Contains(t, build, "fastbuild", "the existing root package must be preserved")
}

func TestInstall_BothRootBuildFiles_PrefersBuildBazel(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, "BUILD"), []byte("# legacy\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "BUILD.bazel"), []byte("# active\n"), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.Contains(t, readFile(t, filepath.Join(root, "BUILD.bazel")), "gavel_lint_config",
		"when both exist, Bazel uses BUILD.bazel, so the filegroup belongs there")
	assert.NotContains(t, readFile(t, filepath.Join(root, "BUILD")), "gavel_lint_config")
}

func TestInstall_AddsGavelRegistry(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, ".bazelrc"))
	assert.Contains(t, bazelrc, gavelRegistryLine,
		"init must point .bazelrc at the gavel registry so gavel_tools resolves")
}

func TestInstall_KeepsBcrAlongsideGavelRegistry(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, ".bazelrc"))
	assert.Contains(t, bazelrc, bcrRegistryLine,
		"declaring any registry drops Bazel's BCR default, so BCR must be added explicitly")
}

func TestInstall_BcrRegistryOrderedBeforeGavel(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, ".bazelrc"))
	bcrAt := strings.Index(bazelrc, bcrRegistryLine)
	gavelAt := strings.Index(bazelrc, gavelRegistryLine)
	require.NotEqual(t, -1, bcrAt)
	require.NotEqual(t, -1, gavelAt)
	assert.Less(t, bcrAt, gavelAt,
		"BCR must precede the gavel registry so the consumer's own BCR modules keep resolving from BCR with unchanged checksums; listing gavel first re-resolves every module through it and breaks repos with lockfile_mode=error")
}

func TestInstall_ExistingBcr_NotDuplicated(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte(bcrRegistryLine+"\n"), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, ".bazelrc"))
	assert.Contains(t, bazelrc, gavelRegistryLine)
	assert.Equal(t, 1, strings.Count(bazelrc, bcrRegistryLine),
		"must not duplicate an existing BCR registry line")
}

func TestInstall_DoesNotDuplicateGavelRegistry(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)
	_, err = installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, ".bazelrc"))
	assert.Equal(t, 1, strings.Count(bazelrc, gavelRegistryLine),
		"registry line must not be duplicated on repeated installs")
}

func TestVerifyStructure_AllPresent(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app", version = "1.0.0")`+"\n")
	inst := installer.NewInstaller()
	_, err := inst.Install(root, allOf("go"))
	require.NoError(t, err)

	issues, err := inst.VerifyStructure(root, allOf("go"))
	require.NoError(t, err)
	assert.Empty(t, issues)
}

func TestVerifyStructure_MissingGavelBazelrc(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app", version = "1.0.0")`+"\n")
	inst := installer.NewInstaller()
	_, err := inst.Install(root, allOf("go"))
	require.NoError(t, err)

	require.NoError(t, os.Remove(filepath.Join(root, installer.GavelBazelrc)))

	issues, err := inst.VerifyStructure(root, allOf("go"))
	require.NoError(t, err)
	assert.Contains(t, strings.Join(issues, "\n"), installer.GavelBazelrc+" not found")
}

func TestVerifyStructure_MissingBazelrc(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, installer.GavelBazelrc), []byte(""), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, installer.GavelModule), []byte(""), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "MODULE.bazel"), []byte(`include("//:.gavel/gavel.MODULE.bazel")`), 0o644))

	inst := installer.NewInstaller()
	issues, err := inst.VerifyStructure(root, allOf("go"))
	require.NoError(t, err)
	assert.Contains(t, strings.Join(issues, "\n"), ".bazelrc not found")
}

func TestVerifyStructure_MissingIncludeLine(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, installer.GavelBazelrc), []byte(""), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, installer.GavelModule), []byte(""), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte("# empty\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "MODULE.bazel"), []byte(`module(name = "app")`+"\n"), 0o644))

	inst := installer.NewInstaller()
	issues, err := inst.VerifyStructure(root, allOf("go"))
	require.NoError(t, err)
	assert.Contains(t, strings.Join(issues, "\n"), ".bazelrc missing")
	assert.Contains(t, strings.Join(issues, "\n"), "MODULE.bazel missing")
}

func TestCatalog_ReturnsTheAspectNames(t *testing.T) {
	inst := installer.NewInstaller()

	assert.NotEmpty(t, inst.Catalog(allOf("go")))
}

func TestModulesFor_AreTheModulesInstallWritesInTheGavelModule(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	inst := installer.NewInstaller()

	modules, err := inst.ModulesFor(root, allOf("python", "go"))
	require.NoError(t, err)
	_, err = inst.Install(root, allOf("python", "go"))
	require.NoError(t, err)

	assert.Equal(t, []string{"gavel_tools_go", "gavel_tools_python"}, modules)
	assert.Equal(t, modules, moduleDepNames(t, root))
}

func TestModulesFor_LeavesOutTheModulesDeclaredOutsideTheGavelModule(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n"+
		`bazel_dep(name = "gavel_tools_go", version = "0.14.0")`+"\n")

	modules, err := installer.NewInstaller().ModulesFor(root, allOf("go", "python"))

	require.NoError(t, err)
	assert.Equal(t, []string{"gavel_tools_python"}, modules)
}

func TestInstall_MultipleLanguages(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	modified, err := installer.NewInstaller().Install(root, allOf("go", "java", "python", "typescript", "rust"))

	require.NoError(t, err)
	assert.True(t, modified[installer.GavelBazelrc])
	assert.True(t, modified[installer.GavelModule])
}

func TestInstall_ExistingBuildFile_AppendsFilegroup(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, "BUILD.bazel"), []byte("load(\"//rules:go.bzl\", \"go_library\")\n"), 0o644))

	modified, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.True(t, modified["BUILD.bazel"])
	build := readFile(t, filepath.Join(root, "BUILD.bazel"))
	assert.Contains(t, build, "go_library")
	assert.Contains(t, build, "gavel_lint_config")
}

func TestInstall_ErrorWhenGavelDirBlocked(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "MODULE.bazel"), []byte(`module(name = "app")`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gavel"), []byte("block"), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create .gavel directory")
}

func TestInstall_ErrorWhenBazelrcWriteFails(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app")`+"\n")
	gavelDir := filepath.Join(root, ".gavel")
	require.NoError(t, os.MkdirAll(gavelDir, 0o755))
	require.NoError(t, os.Chmod(gavelDir, 0o555))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(gavelDir, 0o755)) })

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "install bazelrc")
}

func TestInstall_ErrorWhenBazelrcUnreadable(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app")`+"\n")
	require.NoError(t, os.Chmod(filepath.Join(root, ".bazelrc"), 0o000))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(filepath.Join(root, ".bazelrc"), 0o644)) })

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "install bazelrc")
}

func TestInstall_ErrorWhenModuleUnreadable(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app")`+"\n")
	require.NoError(t, os.Chmod(filepath.Join(root, "MODULE.bazel"), 0o000))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(filepath.Join(root, "MODULE.bazel"), 0o644)) })

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "read the module file MODULE.bazel")
}

func TestInstall_ErrorWhenBuildFileUnreadable(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app")`+"\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, "BUILD.bazel"), []byte("existing"), 0o000))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(filepath.Join(root, "BUILD.bazel"), 0o644)) })

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "install lint config filegroup")
}

func TestVerifyStructure_MissingGavelModule(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app", version = "1.0.0")`+"\n")
	inst := installer.NewInstaller()
	_, err := inst.Install(root, allOf("go"))
	require.NoError(t, err)

	require.NoError(t, os.Remove(filepath.Join(root, installer.GavelModule)))

	issues, err := inst.VerifyStructure(root, allOf("go"))

	require.NoError(t, err)
	assert.Contains(t, strings.Join(issues, "\n"), installer.GavelModule+" not found")
}

func TestInstall_BazelrcUsesEachToolsModule(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go", "java", "python", "typescript", "rust"))
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, installer.GavelBazelrc))
	for _, want := range []string{
		"@gavel_tools_go//lint/aspects:defs.bzl%go_golangci_lint_submission_aspect",
		"@gavel_tools_go//lint/aspects:defs.bzl%go_archtest_submission_aspect",
		"@gavel_tools_java//lint/aspects:defs.bzl%java_pmd_submission_aspect",
		"@gavel_tools_python//lint/aspects:defs.bzl%python_ruff_submission_aspect",
		"@gavel_tools_typescript//lint/aspects:defs.bzl%typescript_eslint_submission_aspect",
		"@gavel_tools_rust//lint/aspects:defs.bzl%rust_clippy_submission_aspect",
		"@gavel_tools//lint/aspects:defs.bzl%rust_archtest_submission_aspect",
	} {
		assert.Contains(t, bazelrc, want)
	}
	assert.NotContains(t, bazelrc, "@gavel//")
}

func TestInstall_Go_WritesDddcheckConfig(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, installer.GavelBazelrc))
	assert.Contains(t, bazelrc, "build:gavel-go-dddcheck --aspects=@gavel_tools_go//lint/aspects:defs.bzl%go_dddcheck_submission_aspect")
	assert.Contains(t, bazelrc, "build:gavel-go-dddcheck --output_groups=gavel_submissions")
}

func TestInstall_Common_WritesNocommentsConfigAndNoExtraModule(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("common"))
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, installer.GavelBazelrc))
	assert.Contains(t, bazelrc, "build:gavel-nocomments --aspects=@gavel_tools//lint/aspects:defs.bzl%nocomments_submission_aspect")
	assert.Contains(t, bazelrc, "build:gavel-nocomments --output_groups=gavel_submissions")
	assert.Empty(t, moduleDepNames(t, root), "nocomments lives in the core module, already a root dep")
}

func TestInstall_WithoutCommon_OmitsCommonSection(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.NotContains(t, readFile(t, filepath.Join(root, installer.GavelBazelrc)), "nocomments")
}

func moduleDepNames(t *testing.T, root string) []string {
	t.Helper()
	matches := regexp.MustCompile(`bazel_dep\(name = "([^"]+)"`).FindAllStringSubmatch(readRaw(t, filepath.Join(root, installer.GavelModule)), -1)
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		names = append(names, match[1])
	}
	return names
}

func TestInstall_MultiLanguage_WritesOneDepPerDistinctModuleSorted(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("typescript", "go", "java", "python", "rust"))
	require.NoError(t, err)

	assert.Equal(t, []string{"gavel_tools_go", "gavel_tools_java", "gavel_tools_python", "gavel_tools_rust", "gavel_tools_typescript"},
		moduleDepNames(t, root), "core gavel_tools stays in the root MODULE.bazel, not duplicated here")
	assert.Contains(t, readFile(t, filepath.Join(root, "MODULE.bazel")), gavelDepLine)
	assert.Contains(t, readFile(t, filepath.Join(root, installer.GavelModule)), `bazel_dep(name = "gavel_tools_go", version = "0.14.0")`)
}

func TestInstall_JavaOnly_WritesOnlyJavaModule(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("java"))
	require.NoError(t, err)

	assert.Equal(t, []string{"gavel_tools_java"}, moduleDepNames(t, root))
	bazelrc := readFile(t, filepath.Join(root, installer.GavelBazelrc))
	assert.NotContains(t, bazelrc, "gavel_tools_go")
	assert.NotContains(t, bazelrc, "gavel_tools_rust")
}

func TestInstall_RustWithoutRulesRs_UsesBaseRustModule(t *testing.T) {
	root := setupWorkspace(t, `bazel_dep(name = "rules_rust", version = "0.60.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("rust"))
	require.NoError(t, err)

	assert.Equal(t, []string{"gavel_tools_rust"}, moduleDepNames(t, root))
}

func TestInstall_ModuleBazelDoesNotDeclareToolRepos(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go", "java", "python"))
	require.NoError(t, err)

	module := readFile(t, filepath.Join(root, installer.GavelModule))
	assert.NotContains(t, module, "repositories.bzl")
	assert.NotContains(t, module, "use_repo_rule")
}

func setupWorkspace(t *testing.T, moduleContent string) string {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "MODULE.bazel"), []byte(moduleContent), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte(""), 0o644))
	return root
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.TrimSpace(string(data))
}

func TestInstall_NoVariantDeps_OutputMatchesGolden(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n"+
		`bazel_dep(name = "rules_rust", version = "0.60.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go", "java", "python", "typescript", "rust"))
	require.NoError(t, err)

	for file, golden := range map[string]string{
		installer.GavelBazelrc: "testdata/gavel.bazelrc",
		installer.GavelModule:  "testdata/gavel.MODULE.bazel",
	} {
		want, err := os.ReadFile(golden)
		require.NoError(t, err)
		assert.Equal(t, string(want), readRaw(t, filepath.Join(root, file)),
			"consumers without a matching ruleset must get exactly the base wiring")
	}
}

func TestInstall_RulesRsConsumer_GetsVariantDepAndAspect(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n"+
		`bazel_dep(name = "rules_rs", version = "0.2.4")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("rust"))
	require.NoError(t, err)

	module := readFile(t, filepath.Join(root, installer.GavelModule))
	assert.Contains(t, module, `bazel_dep(name = "gavel_tools_rust_rs", version = "0.14.0")`)
	assert.Equal(t, []string{"gavel_tools_rust_rs"}, moduleDepNames(t, root),
		"the variant replaces gavel_tools_rust; archtest's core gavel_tools lives in the root MODULE.bazel")

	bazelrc := readFile(t, filepath.Join(root, installer.GavelBazelrc))
	assert.Contains(t, bazelrc, "build:gavel-rust-clippy --aspects=@gavel_tools_rust_rs//lint/aspects:defs.bzl%rust_clippy_submission_aspect")
	assert.Contains(t, bazelrc, "build:gavel-rust-archtest --aspects=@gavel_tools//lint/aspects:defs.bzl%rust_archtest_submission_aspect")
}

func TestInstall_RulesRsConsumer_ForRustOnly(t *testing.T) {
	root := setupWorkspace(t, `bazel_dep(name = "rules_rs", version = "0.2.4")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.NotContains(t, readFile(t, filepath.Join(root, installer.GavelModule)), "gavel_tools_rust_rs",
		"a variant module is only added when its language is selected")
}

func TestInstall_RulesRsConsumer_IsIdempotent(t *testing.T) {
	root := setupWorkspace(t, `bazel_dep(name = "rules_rs", version = "0.2.4")`+"\n")
	inst := installer.NewInstaller()

	_, err := inst.Install(root, allOf("rust"))
	require.NoError(t, err)
	first := readRaw(t, filepath.Join(root, installer.GavelModule)) + readRaw(t, filepath.Join(root, installer.GavelBazelrc)) +
		readRaw(t, filepath.Join(root, "MODULE.bazel"))

	_, err = inst.Install(root, allOf("rust"))
	require.NoError(t, err)
	second := readRaw(t, filepath.Join(root, installer.GavelModule)) + readRaw(t, filepath.Join(root, installer.GavelBazelrc)) +
		readRaw(t, filepath.Join(root, "MODULE.bazel"))

	assert.Equal(t, first, second)
	assert.Equal(t, 1, strings.Count(second, `name = "gavel_tools_rust_rs"`))
}

func readRaw(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func shellcheckBridge() loaddeclaration.BridgeView {
	return loaddeclaration.BridgeView{
		Name: "shellcheck", Aspect: "//tools/lint:shellcheck.bzl%shellcheck_gavel", SARIFSuffix: ".shellcheck.sarif",
		BuildFlags: []string{"--some=flag", "--other"},
	}
}

func TestInstall_Bridges_WritesOneBazelrcConfigPerBridge(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"), shellcheckBridge())
	require.NoError(t, err)

	bazelrc := readFile(t, filepath.Join(root, installer.GavelBazelrc))
	for _, want := range []string{
		"build:gavel-bridge-shellcheck --aspects=//tools/lint:shellcheck.bzl%shellcheck_gavel",
		"build:gavel-bridge-shellcheck --output_groups=gavel_submissions",
		"build:gavel-bridge-shellcheck --some=flag",
		"build:gavel-bridge-shellcheck --other",
	} {
		assert.Contains(t, bazelrc, want)
	}
}

func TestInstall_Bridges_AddNoBazelDep(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	plain := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, nil, shellcheckBridge())
	require.NoError(t, err)
	_, err = installer.NewInstaller().Install(plain, nil)
	require.NoError(t, err)

	assert.Equal(t, readRaw(t, filepath.Join(plain, installer.GavelModule)), readRaw(t, filepath.Join(root, installer.GavelModule)))
	assert.Equal(t, readRaw(t, filepath.Join(plain, "MODULE.bazel")), readRaw(t, filepath.Join(root, "MODULE.bazel")))
}

func TestInstall_Bridges_IsIdempotent(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	inst := installer.NewInstaller()

	_, err := inst.Install(root, allOf("go"), shellcheckBridge())
	require.NoError(t, err)
	first := readRaw(t, filepath.Join(root, installer.GavelBazelrc)) + readRaw(t, filepath.Join(root, ".bazelrc"))
	_, err = inst.Install(root, allOf("go"), shellcheckBridge())
	require.NoError(t, err)
	second := readRaw(t, filepath.Join(root, installer.GavelBazelrc)) + readRaw(t, filepath.Join(root, ".bazelrc"))

	assert.Equal(t, first, second)
}

func TestInstall_Bridges_SameBridgeDeclaredByTwoProjectsIsWrittenOnce(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, nil, shellcheckBridge(), shellcheckBridge())
	require.NoError(t, err)

	assert.Equal(t, 1, strings.Count(readRaw(t, filepath.Join(root, installer.GavelBazelrc)), "build:gavel-bridge-shellcheck --aspects="))
}

func TestInstall_NoBridges_OmitsBridgeSection(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.NotContains(t, readRaw(t, filepath.Join(root, installer.GavelBazelrc)), "Bridges")
}

func TestInstall_WritesNoCommentLines(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root,
		allOf("go", "java", "python", "typescript", "rust", "common"), shellcheckBridge())
	require.NoError(t, err)

	for _, file := range []string{installer.GavelBazelrc, installer.GavelModule, ".bazelrc", "MODULE.bazel"} {
		t.Run(file, func(t *testing.T) {
			raw := readRaw(t, filepath.Join(root, file))
			for _, line := range strings.Split(raw, "\n") {
				assert.False(t, strings.HasPrefix(strings.TrimSpace(line), "#"), "comment line: %q", line)
			}
		})
	}
}

func TestInstall_Bazelrc_SeparatesGroupsWithOneBlankLine(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root,
		allOf("go", "java", "python", "typescript", "rust", "common"), shellcheckBridge())
	require.NoError(t, err)

	raw := readRaw(t, filepath.Join(root, installer.GavelBazelrc))
	assert.False(t, strings.HasPrefix(raw, "\n"))
	assert.NotContains(t, raw, "\n\n\n")
	assert.Equal(t, 6, strings.Count(raw, "\n\n"))
}

func TestInstall_GavelToolsDeclaration(t *testing.T) {
	const header = `module(name = "consumer-app", version = "1.0.0")` + "\n"
	cases := []struct {
		name     string
		existing string
		want     string
	}{
		{
			name:     "OlderPin_IsReplaced",
			existing: header + `bazel_dep(name = "gavel_tools", version = "0.3.6")` + "\n",
			want:     header + gavelDepLine + "\n",
		},
		{
			name:     "SingleQuotes_AreReplaced",
			existing: header + `bazel_dep(name = 'gavel_tools', version = '0.3.6')` + "\n",
			want:     header + `bazel_dep(name = 'gavel_tools', version = '0.14.0')` + "\n",
		},
		{
			name:     "DevDependency_KeepsOtherArguments",
			existing: header + `bazel_dep(name = "gavel_tools", version = "0.3.6", dev_dependency = True)` + "\n",
			want:     header + `bazel_dep(name = "gavel_tools", version = "0.14.0", dev_dependency = True)` + "\n",
		},
		{
			name: "MultiLine_KeepsFormatting",
			existing: header + "bazel_dep(\n    name = \"gavel_tools\",\n    version = \"0.3.6\",\n)\n" +
				`bazel_dep(name = "rules_go", version = "0.50.0")` + "\n",
			want: header + "bazel_dep(\n    name = \"gavel_tools\",\n    version = \"0.14.0\",\n)\n" +
				`bazel_dep(name = "rules_go", version = "0.50.0")` + "\n",
		},
		{
			name:     "VersionBeforeName_IsReplaced",
			existing: header + `bazel_dep(version = "0.3.6", name = "gavel_tools")` + "\n",
			want:     header + `bazel_dep(version = "0.14.0", name = "gavel_tools")` + "\n",
		},
		{
			name:     "CurrentVersionOtherFormatting_IsUntouched",
			existing: header + "bazel_dep(\n    name = \"gavel_tools\",\n    version = \"0.14.0\",\n)\n",
			want:     header + "bazel_dep(\n    name = \"gavel_tools\",\n    version = \"0.14.0\",\n)\n",
		},
		{
			name:     "NoVersionArgument_IsLeftAlone",
			existing: header + `bazel_dep(name = "gavel_tools")` + "\n",
			want:     header + `bazel_dep(name = "gavel_tools")` + "\n",
		},
		{
			name:     "CommentedOut_IsNotADeclaration",
			existing: header + `# bazel_dep(name = "gavel_tools", version = "0.3.6")` + "\n",
			want:     header + `# bazel_dep(name = "gavel_tools", version = "0.3.6")` + "\n\n" + gavelDepLine + "\n",
		},
		{
			name: "SiblingModules_AreNeverMatched",
			existing: header + `bazel_dep(name = "gavel_tools_go", version = "0.3.6")` + "\n" +
				`bazel_dep(name = "gavel_tools_web", version = "0.3.6")` + "\n",
			want: header + `bazel_dep(name = "gavel_tools_go", version = "0.3.6")` + "\n" +
				`bazel_dep(name = "gavel_tools_web", version = "0.3.6")` + "\n\n" + gavelDepLine + "\n",
		},
		{
			name:     "NotDeclared_IsAppended",
			existing: header,
			want:     header + "\n" + gavelDepLine + "\n",
		},
	}

	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			root := setupWorkspace(t, scenario.existing)

			_, err := installer.NewInstaller().Install(root, allOf("go"))
			require.NoError(t, err)

			module := readFile(t, filepath.Join(root, "MODULE.bazel"))
			assert.Equal(t, strings.TrimSpace(scenario.want+"\n"+moduleIncludeLine), module)
		})
	}
}

func TestInstall_AParenthesisInACommentInsideTheCallIsNotTheEndOfTheCall(t *testing.T) {
	existing := `module(name = "consumer-app", version = "1.0.0")` + "\n" +
		"bazel_dep(\n    # (pinned by hand)\n    name = \"gavel_tools\",\n    version = \"0.3.6\",\n)\n"
	root := setupWorkspace(t, existing)

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	module := readFile(t, filepath.Join(root, "MODULE.bazel"))
	assert.Equal(t, 1, strings.Count(module, `"gavel_tools"`))
	assert.Contains(t, module, "# (pinned by hand)\n    name = \"gavel_tools\",\n    version = \"0.14.0\",\n)")
}

func TestInstall_CurrentGavelToolsPin_IsNotReportedAsChanged(t *testing.T) {
	existing := `module(name = "consumer-app", version = "1.0.0")` + "\n" +
		"bazel_dep(\n    name = \"gavel_tools\",\n    version = \"0.14.0\",\n)\n"
	root := setupWorkspace(t, existing+moduleIncludeLine+"\n")

	modified, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.False(t, modified["MODULE.bazel"])
}

func TestInstall_OlderGavelToolsPin_IsReportedAsChanged(t *testing.T) {
	existing := `module(name = "consumer-app", version = "1.0.0")` + "\n" +
		`bazel_dep(name = "gavel_tools", version = "0.3.6")` + "\n"
	root := setupWorkspace(t, existing+moduleIncludeLine+"\n")

	modified, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.True(t, modified["MODULE.bazel"])
}

func activeLines(content, text string) int {
	count := 0
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == text {
			count++
		}
	}
	return count
}

func TestInstall_ACommentedOutModuleIncludeIsNotThere(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n# "+moduleIncludeLine+"\n")

	modified, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	module := readFile(t, filepath.Join(root, "MODULE.bazel"))
	assert.Equal(t, 1, activeLines(module, moduleIncludeLine))
	assert.True(t, modified["MODULE.bazel"])
}

func TestInstall_ACommentedOutBazelrcIncludeIsNotThere(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte("#try-import %workspace%/.gavel/gavel.bazelrc\n"), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.Equal(t, 1, activeLines(readFile(t, filepath.Join(root, ".bazelrc")), "try-import %workspace%/.gavel/gavel.bazelrc"))
}

func TestInstall_CommentedOutRegistriesAreNotThere(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte("# "+bcrRegistryLine+"\n  # "+gavelRegistryLine+"\n"), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	bazelrc := readFile(t, filepath.Join(root, ".bazelrc"))
	assert.Equal(t, 1, activeLines(bazelrc, bcrRegistryLine))
	assert.Equal(t, 1, activeLines(bazelrc, gavelRegistryLine))
}

func TestInstall_AnImportedBazelrcThatCannotBeReadIsNotAnAbsenceOfRegistries(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	original := "import %workspace%/tools/registries.bazelrc\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte(original), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "tools", "registries.bazelrc"), 0o755))

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "registries.bazelrc")
	assert.NotContains(t, readFile(t, filepath.Join(root, ".bazelrc")), "--registry")
}

func TestInstall_AnImportedBazelrcThatDoesNotExistIsAnAbsenceOfRegistries(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte("try-import %workspace%/tools/registries.bazelrc\n"), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	bazelrc := readFile(t, filepath.Join(root, ".bazelrc"))
	assert.Equal(t, 1, activeLines(bazelrc, bcrRegistryLine))
	assert.Equal(t, 1, activeLines(bazelrc, gavelRegistryLine))
}

func TestInstall_ACommentedOutGavelToolsDependencyIsNotThere(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n# "+gavelDepLine+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.Equal(t, 1, activeLines(readFile(t, filepath.Join(root, "MODULE.bazel")), gavelDepLine))
}

func TestInstall_ALineWithIndentationAndATrailingCommentIsThere(t *testing.T) {
	module := `module(name = "consumer-app", version = "1.0.0")` + "\n  " + moduleIncludeLine + "  # generated\n"
	root := setupWorkspace(t, module)
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte(bcrRegistryLine+" # first\n"+gavelRegistryLine+"\ntry-import %workspace%/.gavel/gavel.bazelrc#x\n"), 0o644))

	modified, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(readFile(t, filepath.Join(root, "MODULE.bazel")), moduleIncludeLine))
	bazelrc := readFile(t, filepath.Join(root, ".bazelrc"))
	assert.Equal(t, 1, strings.Count(bazelrc, bcrRegistryLine))
	assert.Equal(t, 1, strings.Count(bazelrc, "try-import %workspace%/.gavel/gavel.bazelrc"))
	assert.False(t, modified[".bazelrc"])
}

func TestInstall_ALineThatOnlyStartsLikeTheOneSearchedIsNotThere(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte("try-import %workspace%/.gavel/gavel.bazelrc.old\n"), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.Equal(t, 1, activeLines(readFile(t, filepath.Join(root, ".bazelrc")), "try-import %workspace%/.gavel/gavel.bazelrc"))
}

func TestVerifyStructure_ACommentedOutIncludeIsMissing(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app", version = "1.0.0")`+"\n")
	inst := installer.NewInstaller()
	_, err := inst.Install(root, allOf("go"))
	require.NoError(t, err)
	module := readFile(t, filepath.Join(root, "MODULE.bazel"))
	require.NoError(t, os.WriteFile(filepath.Join(root, "MODULE.bazel"), []byte(strings.ReplaceAll(module, moduleIncludeLine, "# "+moduleIncludeLine)), 0o644))

	issues, err := inst.VerifyStructure(root, allOf("go"))

	require.NoError(t, err)
	assert.Contains(t, strings.Join(issues, "\n"), "MODULE.bazel missing")
}

func TestInstall_EveryGroupOfTheBazelrcMatchesGolden(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n"+
		`bazel_dep(name = "rules_rs", version = "0.2.4")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("rust", "typescript", "common", "go"), shellcheckBridge())
	require.NoError(t, err)

	want, err := os.ReadFile("testdata/gavel.mixed.bazelrc")
	require.NoError(t, err)
	assert.Equal(t, string(want), readRaw(t, filepath.Join(root, installer.GavelBazelrc)))
}

func TestInstall_TheRootBuildFileItChangedIsReportedWithItsName(t *testing.T) {
	root := setupWorkspace(t, consumerModule)
	require.NoError(t, os.WriteFile(filepath.Join(root, "BUILD"), []byte("# root\n"), 0o644))

	modified, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.True(t, modified["BUILD"])
	assert.False(t, modified["BUILD.bazel"])
}

func TestInstall_ARootBuildFileThatAlreadyDeclaresTheFilegroupIsNotReported(t *testing.T) {
	root := setupWorkspace(t, consumerModule)
	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	modified, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.False(t, modified["BUILD.bazel"])
	assert.False(t, modified["BUILD"])
}

func TestInstall_AModuleFileThatCannotBeReadIsAnErrorNotAnEmptyModule(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\ninclude(\"//:deps/broken.MODULE.bazel\")\n")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "deps", "broken.MODULE.bazel"), 0o755))

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "broken.MODULE.bazel")
}

func TestInstall_AModuleDeclaredInTheRootModuleIsNotWrittenAgain(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n"+
		`bazel_dep(name = "gavel_tools_go", version = "0.14.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go", "python"))
	require.NoError(t, err)

	assert.Equal(t, []string{"gavel_tools_python"}, moduleDepNames(t, root))
}

func TestInstall_AModuleDeclaredInAnotherIncludedFileIsNotWrittenAgain(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n"+
		`include("//:deps/tools.MODULE.bazel")`+"\n")
	write(t, root, "deps/tools.MODULE.bazel", `bazel_dep(name = "gavel_tools_go", version = "0.14.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.Empty(t, moduleDepNames(t, root))
}

func TestInstall_GavelToolsDeclaredInAnIncludedFileIsNotDeclaredInTheRootAgain(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n"+
		`include("//:deps/tools.MODULE.bazel")`+"\n")
	write(t, root, "deps/tools.MODULE.bazel", gavelDepLine+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.NotContains(t, readFile(t, filepath.Join(root, "MODULE.bazel")), `name = "gavel_tools"`)
}

func TestInstall_ThenValidating_AModuleTheRootAlreadyDeclaresIsNotDeclaredTwice(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n"+
		`bazel_dep(name = "gavel_tools_go", version = "0.14.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	issues, err := installer.NewInstaller().VerifyStructure(root, allOf("go"))
	require.NoError(t, err)
	assert.Empty(t, issues)
}

func TestInstall_ASingleQuotedModuleIncludeIsThere(t *testing.T) {
	module := `module(name = "consumer-app", version = "1.0.0")` + "\ninclude('//:.gavel/gavel.MODULE.bazel')\n"
	root := setupWorkspace(t, module)

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(readFile(t, filepath.Join(root, "MODULE.bazel")), "gavel.MODULE.bazel"))
}

func TestInstall_ASingleQuotedGavelModuleIsNotInjectedWithTheDependency(t *testing.T) {
	root := setupWorkspace(t, "module(name = 'gavel', version = '1.0.0')\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.NotContains(t, readFile(t, filepath.Join(root, "MODULE.bazel")), "bazel_dep(name = \"gavel_tools\"")
}

func TestInstall_OnlyTheSelectedToolsAreWritten(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	_, err := installer.NewInstaller().Install(root, map[string][]string{"rust": {"archtest"}})

	require.NoError(t, err)
	module := readFile(t, filepath.Join(root, installer.GavelModule))
	assert.NotContains(t, module, "gavel_tools_rust")
	bazelrc := readFile(t, filepath.Join(root, installer.GavelBazelrc))
	assert.Contains(t, bazelrc, "archtest")
	assert.NotContains(t, bazelrc, "clippy")
}

func TestCatalog_ListsOnlyTheAspectsOfTheSelectedTools(t *testing.T) {
	names := installer.NewInstaller().Catalog(map[string][]string{"go": {"archtest"}})

	require.Len(t, names, 1)
	assert.Contains(t, names[0], "archtest")
}

func TestWrites_ListsEveryFileInstallMayWriteAndTheBuildFileThatItWouldUse(t *testing.T) {
	root := setupWorkspace(t, `module(name = "consumer-app", version = "1.0.0")`+"\n")

	assert.Equal(t, []string{".gavel", ".gavel/gavel.bazelrc", ".gavel/gavel.MODULE.bazel", ".bazelrc", "MODULE.bazel", "BUILD.bazel"}, installer.NewInstaller().Writes(root))

	require.NoError(t, os.WriteFile(filepath.Join(root, "BUILD"), []byte("# root\n"), 0o644))
	assert.Contains(t, installer.NewInstaller().Writes(root), "BUILD")
	assert.NotContains(t, installer.NewInstaller().Writes(root), "BUILD.bazel")
}
