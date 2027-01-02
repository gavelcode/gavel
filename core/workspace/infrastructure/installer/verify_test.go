package installer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/infrastructure/installer"
)

func verify(t *testing.T, root string, selection map[string][]string) []string {
	t.Helper()
	issues, err := installer.NewInstaller().VerifyStructure(root, selection)
	require.NoError(t, err)
	return issues
}

func installedWorkspace(t *testing.T, module string, tooling ...string) string {
	t.Helper()
	root := setupWorkspace(t, module)
	_, err := installer.NewInstaller().Install(root, allOf(tooling...))
	require.NoError(t, err)
	return root
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o644))
}

const consumerModule = `module(name = "app", version = "1.0.0")` + "\n"

func TestVerifyStructure_AWorkspaceThatInitInstalledIsValidForItsTooling(t *testing.T) {
	tooling := []string{"go", "python", "common"}
	root := installedWorkspace(t, consumerModule, tooling...)

	assert.Empty(t, verify(t, root, allOf(tooling...)))
}

func TestVerifyStructure_WithoutTheGavelToolsDependency(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, "MODULE.bazel", consumerModule+`include("//:.gavel/gavel.MODULE.bazel")`+"\n")

	issues := verify(t, root, allOf("go"))

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "MODULE.bazel")
	assert.Contains(t, issues[0], `bazel_dep(name = "gavel_tools"`)
}

func TestVerifyStructure_AnotherGavelToolsVersionIsValid(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	module := readRaw(t, filepath.Join(root, "MODULE.bazel"))
	write(t, root, "MODULE.bazel", strings.ReplaceAll(module, `version = "0.15.0"`, `version = "0.1.2"`))

	assert.Empty(t, verify(t, root, allOf("go")))
}

func TestVerifyStructure_TheRepositoriesOfGavelAndOfItsToolsDoNotNeedTheDependency(t *testing.T) {
	for _, name := range []string{"gavel", "gavel_tools"} {
		root := installedWorkspace(t, `module(name = "`+name+`", version = "1.0.0")`+"\n", "go")

		assert.Empty(t, verify(t, root, allOf("go")), name)
	}
}

func TestVerifyStructure_WithoutTheGavelRegistry(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, ".bazelrc", "try-import %workspace%/.gavel/gavel.bazelrc\n")

	issues := verify(t, root, allOf("go"))

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], ".bazelrc")
	assert.Contains(t, issues[0], "registry")
	assert.Contains(t, issues[0], "https://raw.githubusercontent.com/gavelcode/registry/main/")
}

func TestVerifyStructure_TheRegistryMayBeWrittenForAnyCommandThatReachesBazelBuild(t *testing.T) {
	for _, command := range []string{"common", "build", "always"} {
		root := installedWorkspace(t, consumerModule, "go")
		write(t, root, ".bazelrc", "try-import %workspace%/.gavel/gavel.bazelrc\n"+
			command+" --registry=https://bcr.bazel.build\n"+
			command+" --registry=https://raw.githubusercontent.com/gavelcode/registry/main\n")

		assert.Empty(t, verify(t, root, allOf("go")), command)
	}
}

func TestVerifyStructure_TheRegistryMayBeInAFileThatBazelrcImports(t *testing.T) {
	for _, importer := range []string{"import", "try-import"} {
		root := installedWorkspace(t, consumerModule, "go")
		write(t, root, ".bazelrc", "try-import %workspace%/.gavel/gavel.bazelrc\n"+importer+" %workspace%/tools/registries.bazelrc\n")
		write(t, root, "tools/registries.bazelrc", gavelRegistryLine+"\n"+bcrRegistryLine+"\n")

		assert.Empty(t, verify(t, root, allOf("go")), importer)
	}
}

func TestVerifyUnreadable_AnImportedBazelrcThatCannotBeReadIsToldAsUnreadAndNotAsAMissingRegistry(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, ".bazelrc", "try-import %workspace%/.gavel/gavel.bazelrc\nimport %workspace%/tools/registries.bazelrc\n")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "tools", "registries.bazelrc"), 0o755))

	issues := verifyUnreadable(t, root)

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "cannot be read")
	assert.Contains(t, issues[0], "registries.bazelrc")
	assert.NotContains(t, issues[0], "does not set")
	assert.Empty(t, verify(t, root, allOf("go")), "the structure leaves what only a person repairs to the other check")
}

func TestVerifyStructure_ARegistryOfAnotherConfigOrCommentedOutIsNotThere(t *testing.T) {
	for _, line := range []string{
		"build:ci --registry=https://raw.githubusercontent.com/gavelcode/registry/main/",
		"# " + gavelRegistryLine,
		"common --registry=https://example.com/other",
	} {
		root := installedWorkspace(t, consumerModule, "go")
		write(t, root, ".bazelrc", "try-import %workspace%/.gavel/gavel.bazelrc\n"+bcrRegistryLine+"\n"+line+"\n")

		issues := verify(t, root, allOf("go"))

		require.Len(t, issues, 1, line)
		assert.Contains(t, issues[0], "registry")
	}
}

func TestVerifyStructure_ALanguageAddedToTheToolingNeedsItsModule(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")

	issues := verify(t, root, allOf("go", "python"))

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "gavel_tools_python")
	assert.Contains(t, issues[0], installer.GavelModule)
	assert.Contains(t, issues[0], "MODULE.bazel")
}

func TestVerifyStructure_ATooModuleMayBeDeclaredInTheRootModule(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	module := readRaw(t, filepath.Join(root, "MODULE.bazel"))
	write(t, root, "MODULE.bazel", module+`bazel_dep(name = "gavel_tools_python", version = "0.15.0")`+"\n")

	assert.Empty(t, verify(t, root, allOf("go", "python")))
}

func TestVerifyStructure_WithoutKnowingTheToolingNoModuleIsAsked(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")

	issues, err := installer.NewInstaller().VerifyStructureWithoutTooling(root)

	require.NoError(t, err)
	assert.Empty(t, issues)
}

func TestWithoutTooling_JudgeKeepsAskingOnlyForTheFilesAndTheIncludes(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, "MODULE.bazel", consumerModule+`include("//:.gavel/gavel.MODULE.bazel")`+"\n")
	write(t, root, ".bazelrc", "try-import %workspace%/.gavel/gavel.bazelrc\n")

	issues, err := installer.NewInstaller().WithoutTooling().VerifyStructure(root)

	require.NoError(t, err)
	assert.Empty(t, issues)
}

func TestVerifyStructure_WithoutTheLintConfigFilegroup(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	require.NoError(t, os.Remove(filepath.Join(root, "BUILD.bazel")))

	issues := verify(t, root, allOf("go"))

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "gavel_lint_config")
	assert.Contains(t, issues[0], "BUILD.bazel")
}

func TestVerifyStructure_ACommentedOutLintConfigFilegroupIsNotThere(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, "BUILD.bazel", "# filegroup(\n#     name = \"gavel_lint_config\",\n# )\n")

	issues := verify(t, root, allOf("go"))

	require.Len(t, issues, 1)
}

func TestVerifyStructure_TheLintConfigMayBeAnyRuleInTheRootBuild(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, "BUILD", "exports_files(\n    [\"x\"],\n)\nconfig_group(name = \"gavel_lint_config\")\n")
	require.NoError(t, os.Remove(filepath.Join(root, "BUILD.bazel")))

	assert.Empty(t, verify(t, root, allOf("go")))
}

func TestVerifyStructure_TheLintConfigIsLookedForInTheBuildFileThatBazelReads(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, "BUILD", "filegroup(name = \"gavel_lint_config\")\n")
	write(t, root, "BUILD.bazel", "\n")

	issues := verify(t, root, allOf("go"))

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "BUILD.bazel")
}

func TestStructureOnly_AlsoNeedsTheLintConfigFilegroup(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	require.NoError(t, os.Remove(filepath.Join(root, "BUILD.bazel")))

	issues, err := installer.NewInstaller().WithoutTooling().VerifyStructure(root)

	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "gavel_lint_config")
}

func TestInstall_ACommentedOutLintConfigFilegroupIsNotThere(t *testing.T) {
	root := setupWorkspace(t, consumerModule)
	write(t, root, "BUILD.bazel", "# filegroup(name = \"gavel_lint_config\")\n")

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.NoError(t, err)
	assert.Empty(t, verify(t, root, allOf("go")))
	assert.Equal(t, 1, activeLines(readRaw(t, filepath.Join(root, "BUILD.bazel")), `name = "gavel_lint_config",`))
}

func TestVerifyUnreadable_AModuleFileThatCannotBeReadIsReportedNotTakenForUndeclared(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	require.NoError(t, os.Remove(filepath.Join(root, installer.GavelModule)))
	require.NoError(t, os.MkdirAll(filepath.Join(root, installer.GavelModule), 0o755))

	issues := verifyUnreadable(t, root)

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "gavel.MODULE.bazel")
	assert.Contains(t, issues[0], "cannot be read")
	assert.NotContains(t, issues[0], "declared neither")
	assert.Empty(t, verify(t, root, allOf("go")))
}

func TestVerifyUnreadable_EachFileThatInitReadsIsNamedOnceAndAGoodWorkspaceHasNone(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not stop root")
	}
	assert.Empty(t, verifyUnreadable(t, installedWorkspace(t, consumerModule, "go")))
	for _, file := range []string{".bazelrc", "MODULE.bazel", "BUILD.bazel"} {
		t.Run(file, func(t *testing.T) {
			root := installedWorkspace(t, consumerModule, "go")
			require.NoError(t, os.Chmod(filepath.Join(root, file), 0o000))
			t.Cleanup(func() { require.NoError(t, os.Chmod(filepath.Join(root, file), 0o644)) })

			issues := verifyUnreadable(t, root)

			require.Len(t, issues, 1, issues)
			assert.Contains(t, issues[0], file)
			assert.Contains(t, issues[0], "permission denied")
			assert.Empty(t, verify(t, root, allOf("go")))
			assert.Empty(t, verifyByHand(t, root))
		})
	}
}

func TestCheck_ANeededChangeInAFileThatCannotBeWrittenIsRefusedAndNoChangeIsNot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not stop root")
	}
	root := installedWorkspace(t, consumerModule, "go")
	files := []string{".bazelrc", "MODULE.bazel", "BUILD.bazel"}
	for _, file := range files {
		require.NoError(t, os.Chmod(filepath.Join(root, file), 0o444))
	}
	t.Cleanup(func() {
		for _, file := range files {
			require.NoError(t, os.Chmod(filepath.Join(root, file), 0o644))
		}
	})

	assert.NoError(t, installer.NewInstaller().Check(root, allOf("go")), "init has nothing to change in them")

	require.NoError(t, os.Chmod(filepath.Join(root, "MODULE.bazel"), 0o644))
	write(t, root, "MODULE.bazel", consumerModule)
	require.NoError(t, os.Chmod(filepath.Join(root, "MODULE.bazel"), 0o444))
	err := installer.NewInstaller().Check(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "MODULE.bazel")
	assert.Contains(t, err.Error(), "permission denied")
	assert.Equal(t, consumerModule, readRaw(t, filepath.Join(root, "MODULE.bazel")))
}

func verifyUnreadable(t *testing.T, root string) []string {
	t.Helper()
	issues, err := installer.NewInstaller().VerifyUnreadable(root)
	require.NoError(t, err)
	return issues
}

func TestVerifyStructure_AModuleDeclaredInTwoFilesNamesBothFiles(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	module := readRaw(t, filepath.Join(root, "MODULE.bazel"))
	write(t, root, "MODULE.bazel", module+`bazel_dep(name = "gavel_tools_go", version = "0.15.0")`+"\n")

	issues := verify(t, root, allOf("go"))

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], `bazel_dep(name = "gavel_tools_go")`)
	assert.Contains(t, issues[0], "declared twice")
	assert.Contains(t, issues[0], "MODULE.bazel")
	assert.Contains(t, issues[0], installer.GavelModule)
}

func verifyByHand(t *testing.T, root string) []string {
	t.Helper()
	issues, err := installer.NewInstaller().VerifyByHand(root)
	require.NoError(t, err)
	return issues
}

func TestVerifyByHand_AModuleDeclaredTwiceInOneFileSaysWhichLineToTakeOut(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	module := readRaw(t, filepath.Join(root, "MODULE.bazel"))
	write(t, root, "MODULE.bazel", module+`bazel_dep(name = "rules_go", version = "1")`+"\n"+`bazel_dep(name = "rules_go", version = "2")`+"\n")

	issues := verifyByHand(t, root)

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], `bazel_dep(name = "rules_go")`)
	assert.Contains(t, issues[0], "MODULE.bazel")
	assert.Contains(t, issues[0], "line ")
	assert.Empty(t, verify(t, root, allOf("go")), "init does not repair it, so structure does not list it")
}

func TestVerifyByHand_AModuleDeclaredInTwoFilesOfThePersonSaysWhichLineOfWhichFile(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	module := readRaw(t, filepath.Join(root, "MODULE.bazel"))
	write(t, root, "MODULE.bazel", module+`bazel_dep(name = "rules_go", version = "1")`+"\ninclude(\"//:deps.MODULE.bazel\")\n")
	write(t, root, "deps.MODULE.bazel", "\n"+`bazel_dep(name = "rules_go", version = "1")`+"\n")

	issues := verifyByHand(t, root)

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "line 2 of deps.MODULE.bazel")
}

func TestVerifyByHand_AModuleThatInitRepairsIsNotListed(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	module := readRaw(t, filepath.Join(root, "MODULE.bazel"))
	write(t, root, "MODULE.bazel", module+`bazel_dep(name = "gavel_tools_go", version = "0.15.0")`+"\n")

	assert.Empty(t, verifyByHand(t, root))
	assert.NotEmpty(t, verify(t, root, allOf("go")))
}

func TestVerifyStructure_OnlyTheModulesOfTheSelectedToolsAreAsked(t *testing.T) {
	root := setupWorkspace(t, consumerModule)
	_, err := installer.NewInstaller().Install(root, map[string][]string{"typescript": {"archtest"}})
	require.NoError(t, err)

	assert.Empty(t, verify(t, root, map[string][]string{"rust": {"archtest"}}))
	issues := verify(t, root, map[string][]string{"rust": {"clippy"}})
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "gavel_tools_rust")
}

func TestVerifyStructure_ARegistryOfFetchAloneDoesNotReachBazelBuild(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, ".bazelrc", "try-import %workspace%/.gavel/gavel.bazelrc\n"+
		"fetch --registry=https://bcr.bazel.build\n"+
		"fetch --registry=https://raw.githubusercontent.com/gavelcode/registry/main\n")

	issues := verify(t, root, allOf("go"))

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "registry")
}

func TestVerifyStructure_ARegistryOnALineContinuedWithABackslashIsThere(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	write(t, root, ".bazelrc", "try-import %workspace%/.gavel/gavel.bazelrc\n"+
		"common --registry=https://bcr.bazel.build \\\n"+
		"  --registry=https://raw.githubusercontent.com/gavelcode/registry/main\n")

	assert.Empty(t, verify(t, root, allOf("go")))
}

func TestVerifyByHand_AGavelModuleDeclaredByHandAtAnotherVersionIsAnIssueAndInitLeavesItAlone(t *testing.T) {
	root := setupWorkspace(t, consumerModule+`bazel_dep(name = "gavel_tools_go", version = "0.8.0")`+"\n")
	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	issues := verifyByHand(t, root)

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], `bazel_dep(name = "gavel_tools_go")`)
	assert.Contains(t, issues[0], "0.8.0")
	assert.Contains(t, issues[0], "MODULE.bazel")
	assert.Contains(t, issues[0], "gavel_tools is at 0.15.0")
	assert.Contains(t, readRaw(t, filepath.Join(root, "MODULE.bazel")), `bazel_dep(name = "gavel_tools_go", version = "0.8.0")`)
}

func TestModulesAtAnotherVersion_ListsWhatIsDeclaredByHandAtAnotherVersionThanTheOneInitWrites(t *testing.T) {
	root := setupWorkspace(t, consumerModule+`bazel_dep(name = "gavel_tools_go", version = "0.8.0")`+"\n")
	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	others, err := installer.NewInstaller().ModulesAtAnotherVersion(root)

	require.NoError(t, err)
	assert.Equal(t, []string{"gavel_tools_go 0.8.0 in MODULE.bazel"}, others)
}

func TestVerifyByHand_GavelModulesAtTheSameVersionAreNotAnIssue(t *testing.T) {
	root := setupWorkspace(t, consumerModule+`bazel_dep(name = "gavel_tools_go", version = "0.15.0")`+"\n")
	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	assert.Empty(t, verifyByHand(t, root))
	others, err := installer.NewInstaller().ModulesAtAnotherVersion(root)
	require.NoError(t, err)
	assert.Empty(t, others)
}

func TestVerifyStructure_AModuleAtTwoVersionsUnderTwoRepoNamesIsDeclaredOnce(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	module := readRaw(t, filepath.Join(root, "MODULE.bazel"))
	write(t, root, "MODULE.bazel", module+
		`bazel_dep(name = "rules_cc", version = "0.0.9", repo_name = "cc1")`+"\n"+
		`bazel_dep(name = "rules_cc", version = "0.0.17", repo_name = "cc2")`+"\n"+
		`multiple_version_override(module_name = "rules_cc", versions = ["0.0.9", "0.0.17"])`+"\n")

	assert.Empty(t, verify(t, root, allOf("go")))
	assert.Empty(t, verifyByHand(t, root))
}

func TestVerifyByHand_TwoModulesUnderOneRepoNameAreRefusedAsBazelDoes(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")
	module := readRaw(t, filepath.Join(root, "MODULE.bazel"))
	write(t, root, "MODULE.bazel", module+
		`bazel_dep(name = "rules_cc", version = "0.0.9", repo_name = "x")`+"\n"+
		`bazel_dep(name = "rules_proto", version = "7.0.2", repo_name = "x")`+"\n")

	issues := verifyByHand(t, root)

	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], `repo name "x"`)
	assert.Contains(t, issues[0], "of MODULE.bazel")
}

func TestModulesAtAnotherVersion_TakesTheVersionOfTheGavelToolsDeclaredByHandAsTheReference(t *testing.T) {
	root := setupWorkspace(t, consumerModule+`include("//:deps.MODULE.bazel")`+"\n")
	write(t, root, "deps.MODULE.bazel", `bazel_dep(name = "gavel_tools", version = "0.8.0")`+"\n"+`bazel_dep(name = "gavel_tools_go", version = "0.8.0")`+"\n")
	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	others, err := installer.NewInstaller().ModulesAtAnotherVersion(root)

	require.NoError(t, err)
	assert.Empty(t, others)
	assert.Empty(t, verifyByHand(t, root))
}

func TestModulesAtAnotherVersion_AndVerifyByHandAgreeOnWhatIsAtAnotherVersion(t *testing.T) {
	root := setupWorkspace(t, consumerModule+`include("//:deps.MODULE.bazel")`+"\n")
	write(t, root, "deps.MODULE.bazel", `bazel_dep(name = "gavel_tools", version = "0.8.0")`+"\n"+`bazel_dep(name = "gavel_tools_go", version = "0.7.0")`+"\n")
	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)

	others, err := installer.NewInstaller().ModulesAtAnotherVersion(root)

	require.NoError(t, err)
	assert.Equal(t, []string{"gavel_tools_go 0.7.0 in deps.MODULE.bazel"}, others)
	issues := verifyByHand(t, root)
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "gavel_tools is at 0.8.0")
}

var bazelrcSpellings = []string{
	"try-import %workspace%/.gavel/gavel.bazelrc",
	"import %workspace%/.gavel/gavel.bazelrc",
	"try-import   %workspace%/.gavel/gavel.bazelrc",
	"import\t%workspace%/.gavel/gavel.bazelrc",
	"  import %workspace%/.gavel/gavel.bazelrc  # gavel",
}

func bazelrcWithRegistries(importLine string) string {
	return "common --registry=https://bcr.bazel.build\ncommon --registry=https://raw.githubusercontent.com/gavelcode/registry/main/\n" + importLine + "\n"
}

func TestVerifyStructure_AnImportOrATryImportOfTheGavelBazelrcWithAnySpacesIsThere(t *testing.T) {
	for _, spelling := range bazelrcSpellings {
		root := installedWorkspace(t, consumerModule, "go")
		write(t, root, ".bazelrc", bazelrcWithRegistries(spelling))

		assert.Empty(t, verify(t, root, allOf("go")), spelling)
	}
}

func TestInstall_AnImportOrATryImportOfTheGavelBazelrcWithAnySpacesIsNotAddedAgain(t *testing.T) {
	for _, spelling := range bazelrcSpellings {
		root := installedWorkspace(t, consumerModule, "go")
		original := bazelrcWithRegistries(spelling)
		write(t, root, ".bazelrc", original)

		modified, err := installer.NewInstaller().Install(root, allOf("go"))

		require.NoError(t, err)
		assert.Equal(t, original, readRaw(t, filepath.Join(root, ".bazelrc")), spelling)
		assert.False(t, modified[".bazelrc"], spelling)
	}
}

func TestVerifyTooling_NamesTheModuleAToolNeedsAndIsNotDeclared(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")

	issues, err := installer.NewInstaller().WithoutTooling().VerifyTooling(root, map[string][]string{"java": {"pmd"}})

	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0], "gavel_tools_java")
}

func TestVerifyTooling_AToolWhoseModuleIsThereHasNoIssue(t *testing.T) {
	root := installedWorkspace(t, consumerModule, "go")

	issues, err := installer.NewInstaller().WithoutTooling().VerifyTooling(root, allOf("go"))

	require.NoError(t, err)
	assert.Empty(t, issues)
}
