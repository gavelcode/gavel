package gavelconfig_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const everythingConfig = `
name: my-monorepo
default_branch: develop
bazel_config:
  - ci
  - remote
server:
  url: https://gavel.example.com/api
  token: secret
projects:
  - name: backend
    pattern: //backend/...
    exclude:
      - //backend/legacy/...
      - //backend/gen/...
    tooling:
      go: [golangci-lint, archtest]
      common: [nocomments]
    coverage_options:
      test_size_filters: small,medium
      test_tag_filters: -slow
      instrumentation_filter: //backend/...
    bridges:
      - name: external
        aspect: //tools:aspect.bzl%external
        sarif_suffix: .external.sarif
        build_flags: [--define=a=b, --config=x]
      - name: plain
        aspect: //tools:aspect.bzl%plain
        sarif_suffix: .plain.sarif
    quality_gate:
      findings:
        max_error: 0
        max_warning: 10
        max_note: 20
        min_resolved: 3
      coverage:
        min: 80.5
        min_delta: 0
      new_code_coverage:
        min: 90
      architecture_violations:
        max: 0
        min_resolved: 2
      license:
        forbidden: [GPL-3.0, AGPL-3.0]
  - name: web
    pattern: //web/...
    tooling:
      typescript: [eslint]
    quality_gate:
      findings: {}
  - name: tools
    pattern: //tools/...
    tooling:
      go: [golangci-lint]
`

func declarationOf(t *testing.T, content string) loadgavelspace.Declaration {
	t.Helper()
	parsed, err := gavelconfig.Parse([]byte(content))
	require.NoError(t, err)
	return loadgavelspace.Declaration{
		TenantID:  tenant.LocalTenantID,
		Name:      parsed.Name(),
		Projects:  parsed.Projects(),
		Workspace: parsed.Workspace(),
	}
}

func TestWriteIsParsedAsTheSameDeclarationWithEveryKindOfRule(t *testing.T) {
	declared := declarationOf(t, everythingConfig)
	path := filepath.Join(t.TempDir(), ".gavel", "gavel.yaml")

	require.NoError(t, gavelconfig.Write(path, declared))
	reread, err := gavelconfig.ParseFile(path)

	require.NoError(t, err)
	assert.Equal(t, declared.Name, reread.Name())
	assert.Equal(t, declared.Projects, reread.Projects())
	assert.Equal(t, declared.Workspace, reread.Workspace())
}

func TestWriteIsStableWhenWrittenAgain(t *testing.T) {
	declared := declarationOf(t, everythingConfig)
	first := filepath.Join(t.TempDir(), "gavel.yaml")
	require.NoError(t, gavelconfig.Write(first, declared))
	reread, err := gavelconfig.ParseFile(first)
	require.NoError(t, err)
	second := filepath.Join(t.TempDir(), "gavel.yaml")

	require.NoError(t, gavelconfig.Write(second, loadgavelspace.Declaration{Name: reread.Name(), Projects: reread.Projects(), Workspace: reread.Workspace()}))

	firstBytes, err := os.ReadFile(first)
	require.NoError(t, err)
	secondBytes, err := os.ReadFile(second)
	require.NoError(t, err)
	assert.Equal(t, string(firstBytes), string(secondBytes))
}

func TestWriteKeepsTheSettingsOfTheServer(t *testing.T) {
	declared := declarationOf(t, everythingConfig)
	path := filepath.Join(t.TempDir(), "gavel.yaml")

	require.NoError(t, gavelconfig.Write(path, declared))
	reread, err := gavelconfig.ParseFile(path)

	require.NoError(t, err)
	assert.Equal(t, "https://gavel.example.com/api", reread.Workspace().Server().URL())
	assert.Equal(t, "secret", reread.Workspace().Server().Token())
	assert.Equal(t, []string{"ci", "remote"}, reread.Workspace().BazelConfigs())
	branch, followed := reread.Projects().List()[0].DefaultBranch()
	assert.True(t, followed)
	assert.Equal(t, "develop", branch)
}

func TestWriteOmitsWhatWasNotDeclared(t *testing.T) {
	declared := declarationOf(t, minimalConfig)
	path := filepath.Join(t.TempDir(), "gavel.yaml")

	require.NoError(t, gavelconfig.Write(path, declared))

	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "name: test-mono\nprojects:\n    - name: api\n      pattern: //api/...\n      tooling: {}\n", string(written))
}

func starterDeclaration(t *testing.T, server gavelspacevo.ServerConfig) loadgavelspace.Declaration {
	t.Helper()
	name, err := gavelspacevo.NewGavelspaceID("my-repo")
	require.NoError(t, err)
	projects := declaredproject.Projects{}
	for _, spec := range []struct {
		name, pattern, language string
		tools                   []string
	}{
		{"backend", "//backend/...", "go", []string{"golangci-lint", "archtest", "dddcheck"}},
		{"web", "//web/...", "typescript", []string{"eslint"}},
	} {
		pattern, err := projectvo.NewTargetPattern(spec.pattern)
		require.NoError(t, err)
		scope, err := projectvo.NewScope(pattern, nil)
		require.NoError(t, err)
		selection := map[string][]string{spec.language: spec.tools}
		plan, err := analysisplan.NewPlan(scope, selection, nil, analysisplan.CoverageOptions{})
		require.NoError(t, err)
		project, err := declaredproject.New(spec.name, pattern, []string{spec.language}, declaredproject.StarterGate(selection), plan)
		require.NoError(t, err)
		projects, err = projects.Add(project)
		require.NoError(t, err)
	}
	declared, err := workspace.New(server, nil)
	require.NoError(t, err)
	return loadgavelspace.Declaration{Name: name, Projects: projects, Workspace: declared}
}

const starterText = `name: my-repo
projects:
    - name: backend
      pattern: //backend/...
      tooling:
        go:
            - golangci-lint
            - archtest
            - dddcheck
      quality_gate:
        findings:
            max_error: 0
        coverage:
            min: 60
        architecture_violations:
            max: 0
    - name: web
      pattern: //web/...
      tooling:
        typescript:
            - eslint
      quality_gate:
        findings:
            max_error: 0
        coverage:
            min: 60
`

func TestWriteOfWhatInitProposesIsTheTextInitHasAlwaysWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".gavel", "gavel.yaml")

	require.NoError(t, gavelconfig.Write(path, starterDeclaration(t, gavelspacevo.ServerConfig{})))

	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, starterText, string(written))
}

func TestWriteOfWhatInitProposesWithAServerAddsItAtTheEnd(t *testing.T) {
	server, err := gavelspacevo.NewServerConfig("https://x.example", "t")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "gavel.yaml")

	require.NoError(t, gavelconfig.Write(path, starterDeclaration(t, server)))

	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, starterText+"server:\n    url: https://x.example\n    token: t\n", string(written))
}

func TestWriteLeavesNoTemporaryFileNorChangesTheFileWhenItCannotWrite(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "gavel.yaml")
	require.NoError(t, os.WriteFile(path, []byte("previous"), 0o644))
	require.NoError(t, os.Chmod(folder, 0o555))
	t.Cleanup(func() { require.NoError(t, os.Chmod(folder, 0o755)) })

	err := gavelconfig.Write(path, declarationOf(t, minimalConfig))

	require.Error(t, err)
	kept, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, "previous", string(kept))
	entries, readErr := os.ReadDir(folder)
	require.NoError(t, readErr)
	assert.Len(t, entries, 1)
}

func TestWriteReplacesAnExistingFileWholeAndLeavesOnlyIt(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "gavel.yaml")
	require.NoError(t, os.WriteFile(path, []byte("previous that is much longer than the new one, "+everythingConfig), 0o644))

	require.NoError(t, gavelconfig.Write(path, declarationOf(t, minimalConfig)))

	_, err := gavelconfig.ParseFile(path)
	require.NoError(t, err)
	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestCopyKeepsTheBytesAndTheComments(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source.yaml")
	content := "# why this project\nname: my-monorepo   # trailing\nprojects:\n  - name: api\n    pattern: //api/...\n"
	require.NoError(t, os.WriteFile(source, []byte(content), 0o644))
	destination := filepath.Join(t.TempDir(), ".gavel", "gavel.yaml")

	require.NoError(t, gavelconfig.Copy(source, destination))

	copied, err := os.ReadFile(destination)
	require.NoError(t, err)
	assert.Equal(t, content, string(copied))
}

func TestCopyOfAFileOntoItselfLeavesItAsItWas(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "gavel.yaml")
	require.NoError(t, os.WriteFile(path, []byte("# keep\n"+minimalConfig), 0o644))

	require.NoError(t, gavelconfig.Copy(path, path))
	require.NoError(t, os.Symlink(path, filepath.Join(folder, "alias.yaml")))
	require.NoError(t, gavelconfig.Copy(filepath.Join(folder, "alias.yaml"), path))

	kept, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# keep\n"+minimalConfig, string(kept))
}

func TestCopyOfAFileThatCannotBeReadChangesNothing(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "gavel.yaml")
	require.NoError(t, os.WriteFile(destination, []byte("previous"), 0o644))

	err := gavelconfig.Copy(filepath.Join(t.TempDir(), "missing.yaml"), destination)

	require.Error(t, err)
	kept, readErr := os.ReadFile(destination)
	require.NoError(t, readErr)
	assert.Equal(t, "previous", string(kept))
}

func TestLocateFollowsTheRuleOfTheFinder(t *testing.T) {
	t.Run("an explicit path is the path, found or not", func(t *testing.T) {
		workspaceFolder := t.TempDir()
		explicit := filepath.Join(t.TempDir(), "mine.yaml")

		path, exists := gavelconfig.Locate(workspaceFolder, explicit)
		assert.Equal(t, explicit, path)
		assert.False(t, exists)

		writeAt(t, explicit, minimalConfig)
		path, exists = gavelconfig.Locate(workspaceFolder, explicit)
		assert.Equal(t, explicit, path)
		assert.True(t, exists)
	})
	t.Run("the file of .gavel comes first", func(t *testing.T) {
		workspaceFolder := t.TempDir()
		writeAt(t, filepath.Join(workspaceFolder, ".gavel", "gavel.yaml"), minimalConfig)
		writeAt(t, filepath.Join(workspaceFolder, "gavel.yaml"), minimalConfig)

		path, exists := gavelconfig.Locate(workspaceFolder, "")

		assert.Equal(t, filepath.Join(workspaceFolder, ".gavel", "gavel.yaml"), path)
		assert.True(t, exists)
	})
	t.Run("the file at the root counts", func(t *testing.T) {
		workspaceFolder := t.TempDir()
		writeAt(t, filepath.Join(workspaceFolder, "gavel.yaml"), minimalConfig)

		path, exists := gavelconfig.Locate(workspaceFolder, "")

		assert.Equal(t, filepath.Join(workspaceFolder, "gavel.yaml"), path)
		assert.True(t, exists)
	})
	t.Run("without any file the place to create it is .gavel", func(t *testing.T) {
		workspaceFolder := t.TempDir()

		path, exists := gavelconfig.Locate(workspaceFolder, "")

		assert.Equal(t, filepath.Join(workspaceFolder, ".gavel", "gavel.yaml"), path)
		assert.False(t, exists)
	})
}

func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	return info.Mode().Perm()
}

func TestWriteToANewPathIsReadableByAllWhenThereIsNoToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gavel.yaml")

	require.NoError(t, gavelconfig.Write(path, declarationOf(t, minimalConfig)))

	assert.Equal(t, os.FileMode(0o644), modeOf(t, path))
}

func TestWriteToANewPathIsPrivateWhenTheDeclarationHasAToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gavel.yaml")

	require.NoError(t, gavelconfig.Write(path, declarationOf(t, everythingConfig)))

	assert.Equal(t, os.FileMode(0o600), modeOf(t, path))
}

func TestWriteKeepsThePermissionsOfTheFileItReplaces(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o640, 0o644} {
		path := filepath.Join(t.TempDir(), "gavel.yaml")
		require.NoError(t, os.WriteFile(path, []byte("previous"), mode))
		require.NoError(t, os.Chmod(path, mode))

		require.NoError(t, gavelconfig.Write(path, declarationOf(t, minimalConfig)))

		assert.Equal(t, mode, modeOf(t, path))
	}
}

func TestWriteThroughALinkWritesTheFileItPointsToAndKeepsTheLink(t *testing.T) {
	folder := t.TempDir()
	real := filepath.Join(folder, "real.yaml")
	link := filepath.Join(folder, "gavel.yaml")
	require.NoError(t, os.WriteFile(real, []byte("previous"), 0o600))
	require.NoError(t, os.Symlink(real, link))

	require.NoError(t, gavelconfig.Write(link, declarationOf(t, minimalConfig)))

	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	_, err = gavelconfig.ParseFile(real)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), modeOf(t, real))
}

func TestCopyToANewPathHasThePermissionsOfTheSource(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source.yaml")
	require.NoError(t, os.WriteFile(source, []byte(minimalConfig), 0o600))
	destination := filepath.Join(t.TempDir(), "gavel.yaml")

	require.NoError(t, gavelconfig.Copy(source, destination))

	assert.Equal(t, os.FileMode(0o600), modeOf(t, destination))
}

func TestCopyKeepsThePermissionsOfTheFileItReplacesAndTheLink(t *testing.T) {
	folder := t.TempDir()
	source := filepath.Join(folder, "source.yaml")
	real := filepath.Join(folder, "real.yaml")
	link := filepath.Join(folder, "gavel.yaml")
	require.NoError(t, os.WriteFile(source, []byte(minimalConfig), 0o644))
	require.NoError(t, os.WriteFile(real, []byte("previous"), 0o600))
	require.NoError(t, os.Symlink(real, link))

	require.NoError(t, gavelconfig.Copy(source, link))

	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	assert.Equal(t, os.FileMode(0o600), modeOf(t, real))
	copied, err := os.ReadFile(real)
	require.NoError(t, err)
	assert.Equal(t, minimalConfig, string(copied))
}

func TestCopyLeavesNoTemporaryFileWhenItCannotWrite(t *testing.T) {
	folder := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.yaml")
	require.NoError(t, os.WriteFile(source, []byte(minimalConfig), 0o644))
	require.NoError(t, os.Chmod(folder, 0o555))
	t.Cleanup(func() { require.NoError(t, os.Chmod(folder, 0o755)) })

	require.Error(t, gavelconfig.Copy(source, filepath.Join(folder, "gavel.yaml")))

	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func fileWith(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), mode))
	require.NoError(t, os.Chmod(path, mode))
	return path
}

func TestCopyNeverMakesWhatWasPrivateReadableByOthers(t *testing.T) {
	cases := map[string]struct {
		source, destination os.FileMode
		want                os.FileMode
	}{
		"a private source over a public destination":   {0o600, 0o644, 0o600},
		"a public source over a private destination":   {0o644, 0o600, 0o600},
		"a public source over a public destination":    {0o644, 0o644, 0o644},
		"a read-only source still lets the owner edit": {0o400, 0o400, 0o600},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			source := fileWith(t, minimalConfig, scenario.source)
			destination := fileWith(t, "previous", scenario.destination)

			require.NoError(t, gavelconfig.Copy(source, destination))

			assert.Equal(t, scenario.want, modeOf(t, destination))
		})
	}
}

func TestCopyToANewPathOfAReadOnlySourceLetsTheOwnerEdit(t *testing.T) {
	source := fileWith(t, minimalConfig, 0o400)
	destination := filepath.Join(t.TempDir(), "gavel.yaml")

	require.NoError(t, gavelconfig.Copy(source, destination))

	assert.Equal(t, os.FileMode(0o600), modeOf(t, destination))
}

func TestWriteOfATokenOverAPublicFileMakesItPrivate(t *testing.T) {
	path := fileWith(t, "previous", 0o644)

	require.NoError(t, gavelconfig.Write(path, declarationOf(t, everythingConfig)))

	assert.Equal(t, os.FileMode(0o600), modeOf(t, path))
}

func TestWriteWithoutATokenOverAPublicFileKeepsItPublic(t *testing.T) {
	path := fileWith(t, "previous", 0o644)

	require.NoError(t, gavelconfig.Write(path, declarationOf(t, minimalConfig)))

	assert.Equal(t, os.FileMode(0o644), modeOf(t, path))
}

func TestDeclarationFileLocatesWritesAndCopiesWithTheFunctionsOfThePackage(t *testing.T) {
	folder := t.TempDir()
	file := gavelconfig.NewDeclarationFile()

	path, exists := file.Locate(folder, "")
	require.False(t, exists)
	require.NoError(t, file.Write(path, declarationOf(t, minimalConfig)))
	_, exists = file.Locate(folder, "")
	assert.True(t, exists)
	other := filepath.Join(folder, "other.yaml")
	require.NoError(t, file.Copy(path, other))

	_, err := gavelconfig.ParseFile(other)
	require.NoError(t, err)
}
