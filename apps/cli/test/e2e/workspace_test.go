//go:build e2e

package e2e_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func copiedWorkspace(t *testing.T) string {
	t.Helper()
	return copiedWorkspaceAt(t, t.TempDir())
}

func copiedWorkspaceAt(t *testing.T, target string) string {
	t.Helper()
	source := examplesGoRepo(t)
	bazelRuns.ExpungeWhenDone(t, projectRoot(t), target)
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}
		if strings.HasPrefix(entry.Name(), "bazel-") || relative == filepath.Join(".gavel", "baseline") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	})
	require.NoError(t, err)
	require.NoError(t, diskCache.Use(target))
	return target
}

func initializedWorkspace(t *testing.T) string {
	t.Helper()
	workspace := copiedWorkspace(t)
	initResult := runGavelInDir(t, workspace, "init", "--from=.gavel/gavel.yaml")
	require.Equal(t, 0, initResult.ExitCode, "init should succeed\nstdout: %s\nstderr: %s", initResult.Stdout, initResult.Stderr)
	validateResult := runGavelInDir(t, workspace, "validate")
	require.Equal(t, 0, validateResult.ExitCode, "validate should pass before the case spoils something\nstdout: %s", validateResult.Stdout)
	return workspace
}

func replaceInFile(t *testing.T, path, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), old)
	require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(data), old, replacement, 1)), 0o644))
}

func TestValidate_SaysInvalidWhenWhatGavelNeedsCannotBeUsed(t *testing.T) {
	cases := map[string]struct {
		spoil  func(t *testing.T, workspace string)
		wanted string
	}{
		"no gavel.yaml": {
			spoil: func(t *testing.T, workspace string) {
				require.NoError(t, os.Remove(filepath.Join(workspace, ".gavel", "gavel.yaml")))
			},
			wanted: ".gavel/gavel.yaml not found",
		},
		"a gate that asks for more than a whole": {
			spoil: func(t *testing.T, workspace string) {
				replaceInFile(t, filepath.Join(workspace, ".gavel", "gavel.yaml"), "min: 90", "min: 200")
			},
			wanted: ".gavel/gavel.yaml cannot be used",
		},
		"a tool that does not exist": {
			spoil: func(t *testing.T, workspace string) {
				replaceInFile(t, filepath.Join(workspace, ".gavel", "gavel.yaml"), "golangci-lint", "golangci-lnt")
			},
			wanted: `unknown tool "golangci-lnt"`,
		},
		"a layer that matches no folder": {
			spoil: func(t *testing.T, workspace string) {
				replaceInFile(t, filepath.Join(workspace, ".gavel", "architecture.yml"), "internal/domain/...", "internal/domian/...")
			},
			wanted: ".gavel/architecture.yml cannot be used",
		},
		"dddcheck selected without an architecture file": {
			spoil: func(t *testing.T, workspace string) {
				replaceInFile(t, filepath.Join(workspace, ".gavel", "gavel.yaml"), "[golangci-lint, archtest]", "[dddcheck]")
				require.NoError(t, os.Remove(filepath.Join(workspace, ".gavel", "architecture.yml")))
			},
			wanted: `project "api-gateway" selects dddcheck`,
		},
		"an include that is commented out": {
			spoil: func(t *testing.T, workspace string) {
				replaceInFile(t, filepath.Join(workspace, "MODULE.bazel"), `include("//:.gavel/gavel.MODULE.bazel")`, `# include("//:.gavel/gavel.MODULE.bazel")`)
			},
			wanted: "MODULE.bazel missing",
		},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := initializedWorkspace(t)
			scenario.spoil(t, workspace)

			result := runGavelInDir(t, workspace, "validate")

			assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
			assert.Contains(t, result.Stdout, "INVALID")
			assert.Contains(t, result.Stdout, scenario.wanted)
		})
	}
}

func TestInit_FromAFileThatCannotBeUsedChangesNothing(t *testing.T) {
	workspace := initializedWorkspace(t)
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	good, err := os.ReadFile(filepath.Join(workspace, ".gavel", "gavel.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(bad, []byte(strings.Replace(string(good), "min: 90", "min: 200", 1)), 0o644))
	bazelrcBefore, err := os.ReadFile(filepath.Join(workspace, ".bazelrc"))
	require.NoError(t, err)

	result := runGavelInDir(t, workspace, "init", "--from="+bad)

	assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	assert.Contains(t, result.Stdout, "FAILED")
	after, err := os.ReadFile(filepath.Join(workspace, ".gavel", "gavel.yaml"))
	require.NoError(t, err)
	assert.Equal(t, string(good), string(after))
	bazelrcAfter, err := os.ReadFile(filepath.Join(workspace, ".bazelrc"))
	require.NoError(t, err)
	assert.Equal(t, string(bazelrcBefore), string(bazelrcAfter))
}

func TestInit_FromTheFileThatIsThereKeepsItsCommentsAndValidateStaysValid(t *testing.T) {
	workspace := initializedWorkspace(t)
	path := filepath.Join(workspace, ".gavel", "gavel.yaml")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	commented := "# written by hand\n" + string(data)
	require.NoError(t, os.WriteFile(path, []byte(commented), 0o644))

	result := runGavelInDir(t, workspace, "init", "--from=.gavel/gavel.yaml")

	require.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, commented, string(after))
	assert.Equal(t, 0, runGavelInDir(t, workspace, "validate").ExitCode)
}

func TestValidate_ALayerThatIsALinkInsideTheRepositoryIsValid(t *testing.T) {
	workspace := initializedWorkspace(t)
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "libs"), 0o755))
	require.NoError(t, os.Rename(filepath.Join(workspace, "internal", "domain"), filepath.Join(workspace, "libs", "domain")))
	require.NoError(t, os.Symlink(filepath.Join("..", "libs", "domain"), filepath.Join(workspace, "internal", "domain")))

	result := runGavelInDir(t, workspace, "validate")

	assert.Equal(t, 0, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	assert.Contains(t, result.Stdout, "VALID")
	assert.NotContains(t, result.Stdout, "INVALID")
}

func moveDeclarationToTheRoot(t *testing.T, workspace string) []byte {
	t.Helper()
	inside := filepath.Join(workspace, ".gavel", "gavel.yaml")
	data, err := os.ReadFile(inside)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "gavel.yaml"), data, 0o644))
	require.NoError(t, os.Remove(inside))
	return data
}

func TestInit_AFileAtTheRootDeclaresTheWorkspaceAndIsNeverReplaced(t *testing.T) {
	workspace := initializedWorkspace(t)
	declared := moveDeclarationToTheRoot(t, workspace)

	plain := runGavelInDir(t, workspace, "init")

	assert.Equal(t, 0, plain.ExitCode, "stdout: %s\nstderr: %s", plain.Stdout, plain.Stderr)
	assert.Contains(t, plain.Stdout, "Config already exists: gavel.yaml")
	assert.Contains(t, plain.Stdout, "--force writes .gavel/gavel.yaml, not gavel.yaml: add --config=gavel.yaml")
	_, err := os.Stat(filepath.Join(workspace, ".gavel", "gavel.yaml"))
	require.ErrorIs(t, err, os.ErrNotExist)

	other := filepath.Join(t.TempDir(), "other.yaml")
	require.NoError(t, os.WriteFile(other, []byte(strings.Replace(string(declared), "min: 90", "min: 80", 1)), 0o644))
	reapplied := runGavelInDir(t, workspace, "init", "--from="+other)

	require.Equal(t, 0, reapplied.ExitCode, "stdout: %s\nstderr: %s", reapplied.Stdout, reapplied.Stderr)
	root, err := os.ReadFile(filepath.Join(workspace, "gavel.yaml"))
	require.NoError(t, err)
	assert.Equal(t, string(declared), string(root))
	_, err = os.Stat(filepath.Join(workspace, ".gavel", "gavel.yaml"))
	assert.NoError(t, err)
}

const oneBridgeNameForTwoAspects = `name: example-go-repo
projects:
    - name: one
      pattern: //a/...
      tooling:
        go: [golangci-lint]
      bridges:
        - name: shared
          aspect: //tools:one.bzl%one
          sarif_suffix: .shared.sarif
    - name: two
      pattern: //b/...
      tooling:
        go: [golangci-lint]
      bridges:
        - name: shared
          aspect: //tools:two.bzl%two
          sarif_suffix: .shared.sarif
`

func TestValidate_OneBridgeNameGivenToTwoAspectsIsInvalid(t *testing.T) {
	workspace := initializedWorkspace(t)
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "gavel.yaml"), []byte(oneBridgeNameForTwoAspects), 0o644))

	result := runGavelInDir(t, workspace, "validate")

	assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	assert.Contains(t, result.Stdout, "INVALID")
	assert.Contains(t, result.Stdout, `bridge "shared" is declared with different aspects or build_flags in different projects`)
}

func TestInit_FromAFileThatGivesOneBridgeNameToTwoAspectsChangesNothing(t *testing.T) {
	workspace := copiedWorkspace(t)
	require.NoError(t, os.Remove(filepath.Join(workspace, ".gavel", "gavel.yaml")))
	bazelrcBefore, err := os.ReadFile(filepath.Join(workspace, ".bazelrc"))
	require.NoError(t, err)
	clashing := filepath.Join(t.TempDir(), "clashing.yaml")
	require.NoError(t, os.WriteFile(clashing, []byte(oneBridgeNameForTwoAspects), 0o644))

	result := runGavelInDir(t, workspace, "init", "--from="+clashing)

	assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	assert.Contains(t, result.Stdout+result.Stderr, "different aspects")
	_, err = os.Stat(filepath.Join(workspace, ".gavel", "gavel.yaml"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
	bazelrcAfter, err := os.ReadFile(filepath.Join(workspace, ".bazelrc"))
	require.NoError(t, err)
	assert.Equal(t, string(bazelrcBefore), string(bazelrcAfter))
}

func TestInit_FromAFileThatSelectsDDDCheckWithoutFoldersToProposeLayersChangesNothing(t *testing.T) {
	workspace := copiedWorkspace(t)
	require.NoError(t, os.RemoveAll(filepath.Join(workspace, "internal")))
	require.NoError(t, os.Remove(filepath.Join(workspace, ".gavel", "architecture.yml")))
	declared := filepath.Join(workspace, ".gavel", "gavel.yaml")
	before, err := os.ReadFile(declared)
	require.NoError(t, err)
	bazelrcBefore, err := os.ReadFile(filepath.Join(workspace, ".bazelrc"))
	require.NoError(t, err)
	wanted := filepath.Join(t.TempDir(), "ddd.yaml")
	require.NoError(t, os.WriteFile(wanted, []byte(strings.Replace(string(before), "[golangci-lint, archtest]", "[dddcheck]", 1)), 0o644))

	result := runGavelInDir(t, workspace, "init", "--from="+wanted)

	assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	assert.Contains(t, result.Stdout+result.Stderr, "take dddcheck out of its tooling")
	after, err := os.ReadFile(declared)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
	bazelrcAfter, err := os.ReadFile(filepath.Join(workspace, ".bazelrc"))
	require.NoError(t, err)
	assert.Equal(t, string(bazelrcBefore), string(bazelrcAfter))
	_, err = os.Stat(filepath.Join(workspace, ".gavel", "architecture.yml"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
}
