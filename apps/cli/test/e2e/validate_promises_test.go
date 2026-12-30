//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	validHeadline   = "VALID  Gavel structure is valid"
	invalidHeadline = "INVALID  Gavel structure has issues"
	repairWithInit  = "Run gavel init --from=.gavel/gavel.yaml to install the Bazel files again."
	correctByHand   = "Correct it by hand: gavel init does not rewrite it."

	setupBridgesDeclaration = `name: shop
projects:
    - name: one
      pattern: //a/...
      tooling:
        go: [golangci-lint]
      bridges:
        - name: shellcheck
          aspect: //tools:checks.bzl%shellcheck
          sarif_suffix: .sc.sarif
    - name: two
      pattern: //b/...
      tooling:
        go: [golangci-lint]
      bridges:
        - name: shellcheck
          aspect: SECOND_ASPECT
          sarif_suffix: .sc.sarif
`
)

func setupValidInitialized(t *testing.T) string {
	t.Helper()
	root := setupInitialized(t)
	result := setupRun(t, root, "validate")
	require.Equal(t, 0, result.ExitCode, setupSaid(result))
	require.Contains(t, result.Stdout, validHeadline)
	return root
}

func setupWithoutLintConfigTarget(t *testing.T, root string) string {
	t.Helper()
	build := setupRead(t, root, "BUILD.bazel")
	start := strings.Index(build, "filegroup(")
	require.GreaterOrEqual(t, start, 0)
	return build[:start]
}

func setupAssertInvalid(t *testing.T, result gavelResult, problems ...string) {
	t.Helper()
	assert.Equal(t, 1, result.ExitCode, setupSaid(result))
	assert.Contains(t, result.Stdout, invalidHeadline)
	assert.NotContains(t, result.Stdout, validHeadline+"\n")
	for _, problem := range problems {
		assert.Contains(t, result.Stdout, problem)
	}
}

func TestValidatePromises(t *testing.T) {
	t.Run("validate-02 and validate-12 a problem ends with 1 and a good workspace with 0", func(t *testing.T) {
		root := setupInitialized(t)

		good := setupRun(t, root, "validate")
		assert.Equal(t, 0, good.ExitCode, setupSaid(good))
		assert.Contains(t, good.Stdout, validHeadline)

		require.NoError(t, os.Remove(filepath.Join(root, ".gavel", "gavel.bazelrc")))
		broken := setupRun(t, root, "validate")
		setupAssertInvalid(t, broken, ".gavel/gavel.bazelrc not found")
	})

	t.Run("validate-03 a missing gavel.yaml is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		require.NoError(t, os.Rename(filepath.Join(root, ".gavel", "gavel.yaml"), filepath.Join(root, ".gavel", "gavel.yaml.away")))

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, ".gavel/gavel.yaml not found")
	})

	t.Run("validate-04 validate changes no file", func(t *testing.T) {
		root := setupValidInitialized(t)
		beforeGood := setupTree(t, root)

		good := setupRun(t, root, "validate")

		assert.Equal(t, 0, good.ExitCode, setupSaid(good))
		assert.Empty(t, setupChanged(beforeGood, setupTree(t, root)))

		require.NoError(t, os.Remove(filepath.Join(root, ".gavel", "gavel.bazelrc")))
		setupWrite(t, root, ".gavel/architecture.yml", strings.Replace(setupRead(t, root, ".gavel/architecture.yml"), "layers:", "layerz:", 1))
		mkdirErr := os.MkdirAll(filepath.Join(root, ".gavel", "baseline", "old"), 0o755)
		require.NoError(t, mkdirErr)
		beforeBroken := setupTree(t, root)

		broken := setupRun(t, root, "validate")

		setupAssertInvalid(t, broken)
		assert.Empty(t, setupChanged(beforeBroken, setupTree(t, root)))
	})

	t.Run("validate-05 a root BUILD file without the gavel_lint_config target is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupWrite(t, root, "BUILD.bazel", setupWithoutLintConfigTarget(t, root))

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, "BUILD.bazel does not declare the target gavel_lint_config")
	})

	t.Run("validate-06 a commented out gavel_lint_config target does not count", func(t *testing.T) {
		root := setupValidInitialized(t)
		build := setupRead(t, root, "BUILD.bazel")
		withoutTarget := setupWithoutLintConfigTarget(t, root)
		var commented []string
		for _, line := range strings.Split(strings.TrimSuffix(build[len(withoutTarget):], "\n"), "\n") {
			commented = append(commented, "# "+line)
		}
		setupWrite(t, root, "BUILD.bazel", withoutTarget+strings.Join(commented, "\n")+"\n")

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, "BUILD.bazel does not declare the target gavel_lint_config")
		setupWrite(t, root, "BUILD.bazel", withoutTarget)
		notThere := setupRun(t, root, "validate")
		assert.Equal(t, notThere.Stdout, result.Stdout)
	})

	t.Run("validate-07 archtest or dddcheck without an architecture.yml is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		require.NoError(t, os.Remove(filepath.Join(root, ".gavel", "architecture.yml")))

		archtest := setupRun(t, root, "validate")

		setupAssertInvalid(t, archtest, `project "api" selects archtest`)

		setupReplace(t, root, ".gavel/gavel.yaml", "[golangci-lint, archtest]", "[dddcheck]")
		dddcheck := setupRun(t, root, "validate")
		setupAssertInvalid(t, dddcheck, `project "api" selects dddcheck`)

		setupReplace(t, root, ".gavel/gavel.yaml", "[dddcheck]", "[golangci-lint]")
		withoutLayers := setupRun(t, root, "validate")
		assert.Equal(t, 0, withoutLayers.ExitCode, "a project that needs no layers is fine without the file: "+setupSaid(withoutLayers))
	})

	t.Run("validate-08 a baseline file that cannot be read names the file and the line", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupWrite(t, root, ".gavel/baseline/api/findings", "first-fingerprint\n<<<<<<< HEAD\nsecond-fingerprint\n")

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, ".gavel/baseline/api/findings: line 2 is a merge conflict marker; fix it or restore it from git")

		setupWrite(t, root, ".gavel/baseline/api/findings", "first-fingerprint\nhello world\nsecond-fingerprint\n")
		harmless := setupRun(t, root, "validate")
		assert.Equal(t, 0, harmless.ExitCode, "text that is not a marker is read: "+setupSaid(harmless))
	})

	t.Run("validate-09 it never advises to delete the baseline folder of a declared project, also when its name has a slash", func(t *testing.T) {
		root := setupBareRepository(t)
		declared := strings.NewReplacer("name: api", "name: team/app").Replace(setupGoToolsDeclaration)
		init := setupRun(t, root, "init", "--from="+setupDeclarationFile(t, declared))
		require.Equal(t, 0, init.ExitCode, setupSaid(init))
		setupWrite(t, root, ".gavel/baseline/team/app/findings", "first-fingerprint\n")

		result := setupRun(t, root, "validate")

		assert.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Contains(t, result.Stdout, validHeadline)
		assert.NotContains(t, result.Stdout, "is of no declared project")
		assert.NotContains(t, result.Stdout, "delete it")

		setupWrite(t, root, ".gavel/baseline/team/old/findings", "first-fingerprint\n")
		setupWrite(t, root, ".gavel/baseline/other/findings", "first-fingerprint\n")
		noted := setupRun(t, root, "validate")

		assert.Equal(t, 0, noted.ExitCode, setupSaid(noted))
		assert.Contains(t, noted.Stdout, ".gavel/baseline/team/old is of no declared project, so no run reads it (the declared projects are: team/app)")
		assert.Contains(t, noted.Stdout, ".gavel/baseline/other is of no declared project")
		assert.NotContains(t, noted.Stdout, ".gavel/baseline/team is of no declared project")
		assert.NotContains(t, noted.Stdout, ".gavel/baseline/team/app is of no declared project")
		assert.FileExists(t, filepath.Join(root, ".gavel", "baseline", "team", "app", "findings"))
	})

	t.Run("validate-10 a layer that matches no folder is a problem that names the layer", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupReplace(t, root, ".gavel/architecture.yml", "internal/domain/...", "internal/domian/...")

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, "layers that match no folder of the repository: domain (internal/domian/...)")
	})

	t.Run("validate-11 a key of architecture.yml that nothing reads is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupReplace(t, root, ".gavel/architecture.yml", "layers:", "layerz:")

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, `the key "layerz" is not one this file knows`)
	})

	t.Run("validate-14 each problem comes with what to do", func(t *testing.T) {
		cases := []struct {
			name   string
			spoil  func(t *testing.T, root string)
			advice string
		}{
			{"no declaration", func(t *testing.T, root string) {
				require.NoError(t, os.Remove(filepath.Join(root, ".gavel", "gavel.yaml")))
			}, "Run gavel init to create it."},
			{"no generated bazelrc", func(t *testing.T, root string) {
				require.NoError(t, os.Remove(filepath.Join(root, ".gavel", "gavel.bazelrc")))
			}, repairWithInit},
			{"no architecture file", func(t *testing.T, root string) {
				require.NoError(t, os.Remove(filepath.Join(root, ".gavel", "architecture.yml")))
			}, "Write .gavel/architecture.yml, or run gavel init --from=.gavel/gavel.yaml to propose one from the folders it knows."},
			{"an unknown key", func(t *testing.T, root string) {
				setupReplace(t, root, ".gavel/architecture.yml", "layers:", "layerz:")
			}, correctByHand},
			{"a baseline in conflict", func(t *testing.T, root string) {
				setupWrite(t, root, ".gavel/baseline/api/findings", "<<<<<<< HEAD\n")
			}, "fix it or restore it from git"},
		}
		for _, scenario := range cases {
			t.Run(scenario.name, func(t *testing.T) {
				root := setupValidInitialized(t)
				scenario.spoil(t, root)

				result := setupRun(t, root, "validate")

				setupAssertInvalid(t, result, scenario.advice)
			})
		}

		root := setupValidInitialized(t)
		setupReplace(t, root, ".gavel/architecture.yml", "layers:", "layerz:")
		require.NoError(t, os.Remove(filepath.Join(root, ".gavel", "gavel.bazelrc")))
		several := setupRun(t, root, "validate")
		setupAssertInvalid(t, several, repairWithInit, correctByHand)
	})

	t.Run("validate-16 a .bazelrc that does not import the generated one is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupReplace(t, root, ".bazelrc", setupTryImportLine, "# "+setupTryImportLine)

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, ".bazelrc missing: try-import %workspace%/.gavel/gavel.bazelrc")
	})

	t.Run("validate-17 a workspace that does not declare gavel_tools is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		version := setupToolsVersion(t, root)
		declaration := `bazel_dep(name = "gavel_tools", version = "` + version + `")`
		setupReplace(t, root, "MODULE.bazel", declaration+"\n", "")

		deleted := setupRun(t, root, "validate")

		setupAssertInvalid(t, deleted, `MODULE.bazel does not declare bazel_dep(name = "gavel_tools")`)

		setupWrite(t, root, "MODULE.bazel", setupRead(t, root, "MODULE.bazel")+"# "+declaration+"\n")
		commented := setupRun(t, root, "validate")
		setupAssertInvalid(t, commented, `MODULE.bazel does not declare bazel_dep(name = "gavel_tools")`)
	})

	t.Run("validate-18 a .bazelrc without the Gavel registry is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupReplace(t, root, ".bazelrc", setupToolsRegistryLine+"\n", "")

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, ".bazelrc does not set the registry https://raw.githubusercontent.com/gavelcode/registry/main/")
	})

	t.Run("validate-19 a selected tool whose module nobody declares is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupReplace(t, root, ".gavel/gavel.yaml", "go: [golangci-lint, archtest]", "java: [pmd]")

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, `bazel_dep(name = "gavel_tools_java") is declared neither in MODULE.bazel nor in .gavel/gavel.MODULE.bazel`)
	})

	t.Run("validate-20 it does not ask for the module of a tool that no project selects", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupWrite(t, root, ".gavel/gavel.MODULE.bazel", "")

		result := setupRun(t, root, "validate")

		setupAssertInvalid(t, result, `bazel_dep(name = "gavel_tools_go") is declared neither in MODULE.bazel nor in .gavel/gavel.MODULE.bazel`)
		for _, language := range []string{"java", "python", "rust", "typescript"} {
			assert.NotContains(t, result.Stdout, "gavel_tools_"+language)
		}
	})

	t.Run("validate-21 two module files that declare the same repo name are both named", func(t *testing.T) {
		root := setupValidInitialized(t)
		version := setupToolsVersion(t, root)
		byHand := `bazel_dep(name = "gavel_tools_go", version = "` + version + `")` + "\n"
		setupWrite(t, root, "MODULE.bazel", setupRead(t, root, "MODULE.bazel")+byHand)

		inMain := setupRun(t, root, "validate")

		setupAssertInvalid(t, inMain, `bazel_dep(name = "gavel_tools_go") is declared twice in .gavel/gavel.MODULE.bazel and MODULE.bazel`)

		setupWrite(t, root, "MODULE.bazel", strings.Replace(setupRead(t, root, "MODULE.bazel"), byHand, "", 1)+"include(\"//:mine.MODULE.bazel\")\n")
		setupWrite(t, root, "mine.MODULE.bazel", byHand)
		inIncluded := setupRun(t, root, "validate")
		setupAssertInvalid(t, inIncluded, `bazel_dep(name = "gavel_tools_go") is declared twice in`, ".gavel/gavel.MODULE.bazel", "mine.MODULE.bazel")
	})

	t.Run("validate-22 a gavel_tools module by hand at another version is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		version := setupToolsVersion(t, root)
		setupWrite(t, root, ".gavel/gavel.MODULE.bazel", "")
		setupWrite(t, root, "MODULE.bazel", setupRead(t, root, "MODULE.bazel")+`bazel_dep(name = "gavel_tools_go", version = "0.0.1")`+"\n")

		older := setupRun(t, root, "validate")

		setupAssertInvalid(t, older, `bazel_dep(name = "gavel_tools_go") is at 0.0.1 in MODULE.bazel, and gavel_tools is at `+version)

		setupReplace(t, root, "MODULE.bazel", `version = "0.0.1"`, `version = "`+version+`"`)
		same := setupRun(t, root, "validate")
		assert.Equal(t, 0, same.ExitCode, setupSaid(same))
		assert.Contains(t, same.Stdout, validHeadline)
	})

	t.Run("validate-23 an imported file that cannot be read is told as such and not as a missing registry", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupReplace(t, root, ".bazelrc", setupToolsRegistryLine+"\n", "")
		setupWrite(t, root, ".bazelrc", setupRead(t, root, ".bazelrc")+"import %workspace%/extra.bazelrc\n")
		setupWrite(t, root, "extra.bazelrc", "build --verbose_failures\n")

		readable := setupRun(t, root, "validate")
		setupAssertInvalid(t, readable, "does not set the registry")
		assert.NotContains(t, readable.Stdout, "cannot be read")

		setupUnreadable(t, root, "extra.bazelrc")
		unreadable := setupRun(t, root, "validate")

		setupAssertInvalid(t, unreadable, "the registries cannot be checked, because a .bazelrc cannot be read", "extra.bazelrc", "permission denied")
		assert.NotContains(t, unreadable.Stdout, "does not set the registry")
	})

	t.Run("validate-24 a baseline folder of an undeclared project is a note and not a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		require.NoError(t, os.MkdirAll(filepath.Join(root, ".gavel", "baseline", "old"), 0o755))

		result := setupRun(t, root, "validate")

		assert.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Contains(t, result.Stdout, validHeadline)
		assert.Contains(t, result.Stdout, ".gavel/baseline/old is of no declared project, so no run reads it (the declared projects are: api)")
		assert.DirExists(t, filepath.Join(root, ".gavel", "baseline", "old"))
	})

	t.Run("validate-25 with --config it checks the file that you name", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupWrite(t, root, "ci/gavel.yaml", strings.Replace(setupRead(t, root, ".gavel/gavel.yaml"), "golangci-lint", "golangci-lnt", 1))

		result := setupRun(t, root, "validate", "--config=ci/gavel.yaml")

		setupAssertInvalid(t, result, `ci/gavel.yaml cannot be used`, `unknown tool "golangci-lnt"`)
		assert.NotContains(t, result.Stdout, ".gavel/gavel.yaml")
		assert.Equal(t, 0, setupRun(t, root, "validate").ExitCode, "the file of .gavel is good")
	})

	t.Run("validate-26 a --config that does not exist is advised to be created and not another", func(t *testing.T) {
		root := setupValidInitialized(t)

		result := setupRun(t, root, "validate", "--config=ci/gavel.yaml")

		setupAssertInvalid(t, result, "ci/gavel.yaml not found", "Run gavel init --config=ci/gavel.yaml to create it.")
		assert.NotContains(t, result.Stdout, "Run gavel init to create it.")
		require.NoError(t, os.Remove(filepath.Join(root, ".gavel", "gavel.yaml")))
		defaultPath := setupRun(t, root, "validate")
		assert.Contains(t, defaultPath.Stdout, "Run gavel init to create it.")
	})

	t.Run("validate-27 an empty --config is refused", func(t *testing.T) {
		root := setupValidInitialized(t)

		result := setupRun(t, root, "validate", "--config=")

		assert.Equal(t, 1, result.ExitCode, setupSaid(result))
		assert.Contains(t, setupSaid(result), "the config path was given empty")
		assert.NotContains(t, result.Stdout, validHeadline)
		assert.Equal(t, 0, setupRun(t, root, "validate").ExitCode, ".gavel/gavel.yaml is good, so checking it instead would say valid")
	})

	t.Run("validate-28 the same bridge name with two aspects in two projects is a problem", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupWrite(t, root, ".gavel/gavel.yaml", strings.Replace(setupBridgesDeclaration, "SECOND_ASPECT", "//tools:checks.bzl%shellcheck", 1))
		same := setupRun(t, root, "validate")
		assert.Equal(t, 0, same.ExitCode, "one aspect for the name is fine: "+setupSaid(same))

		setupWrite(t, root, ".gavel/gavel.yaml", strings.Replace(setupBridgesDeclaration, "SECOND_ASPECT", "//tools:other.bzl%shellcheck", 1))
		different := setupRun(t, root, "validate")

		setupAssertInvalid(t, different, `bridge "shellcheck" is declared with different aspects or build_flags in different projects`)
	})

	t.Run("validate-29 a .bazelrc line continued with a backslash is read as one line", func(t *testing.T) {
		root := setupValidInitialized(t)
		setupReplace(t, root, ".bazelrc", setupToolsRegistryLine, "common \\\n    --registry=https://raw.githubusercontent.com/gavelcode/registry/main/")

		result := setupRun(t, root, "validate")

		assert.Equal(t, 0, result.ExitCode, setupSaid(result))
		assert.Contains(t, result.Stdout, validHeadline)
		setupReplace(t, root, ".bazelrc", "common \\\n    --registry=https://raw.githubusercontent.com/gavelcode/registry/main/", "common \\\n    --registry=https://example.com/other/")
		other := setupRun(t, root, "validate")
		setupAssertInvalid(t, other, "does not set the registry")
	})
}
