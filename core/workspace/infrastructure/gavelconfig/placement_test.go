package gavelconfig_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/infrastructure/gavelconfig"
)

func realTemp(t *testing.T) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return real
}

func put(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestLandingOfAFileIsTheFileAndItExists(t *testing.T) {
	root := realTemp(t)
	put(t, filepath.Join(root, "a.yaml"), "x")

	landing, exists := gavelconfig.Landing(filepath.Join(root, "a.yaml"))

	assert.Equal(t, filepath.Join(root, "a.yaml"), landing)
	assert.True(t, exists)
}

func TestLandingOfAFileThatIsNotThereIsWhereItWouldBeWritten(t *testing.T) {
	root := realTemp(t)

	landing, exists := gavelconfig.Landing(filepath.Join(root, "new", "a.yaml"))

	assert.Equal(t, filepath.Join(root, "new", "a.yaml"), landing)
	assert.False(t, exists)
}

func TestLandingOfALinkToAFileIsTheFileItPointsTo(t *testing.T) {
	root := realTemp(t)
	put(t, filepath.Join(root, "README.md"), "# readme")
	require.NoError(t, os.Symlink("README.md", filepath.Join(root, "alias.yaml")))

	landing, exists := gavelconfig.Landing(filepath.Join(root, "alias.yaml"))

	assert.Equal(t, filepath.Join(root, "README.md"), landing)
	assert.True(t, exists)
}

func TestLandingThroughALinkedFolderIsInTheFolderItPointsTo(t *testing.T) {
	root, outside := realTemp(t), realTemp(t)
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "linked")))

	landing, exists := gavelconfig.Landing(filepath.Join(root, "linked", "deeper", "x.yaml"))

	assert.Equal(t, filepath.Join(outside, "deeper", "x.yaml"), landing)
	assert.False(t, exists)
}

func TestLandingOfALinkThatPointsNowhereIsWhereTheLinkWouldBeWritten(t *testing.T) {
	root, outside := realTemp(t), realTemp(t)
	require.NoError(t, os.Symlink("nowhere", filepath.Join(root, "relative.yaml")))
	require.NoError(t, os.Symlink(filepath.Join(outside, "target.yaml"), filepath.Join(root, "absolute.yaml")))
	require.NoError(t, os.Symlink("../"+filepath.Base(outside)+"/far.yaml", filepath.Join(root, "up.yaml")))

	relative, relativeExists := gavelconfig.Landing(filepath.Join(root, "relative.yaml"))
	absolute, absoluteExists := gavelconfig.Landing(filepath.Join(root, "absolute.yaml"))
	upward, _ := gavelconfig.Landing(filepath.Join(root, "up.yaml"))

	assert.Equal(t, filepath.Join(root, "nowhere"), relative)
	assert.False(t, relativeExists)
	assert.Equal(t, filepath.Join(outside, "target.yaml"), absolute)
	assert.False(t, absoluteExists)
	assert.Equal(t, filepath.Join(filepath.Dir(root), filepath.Base(outside), "far.yaml"), upward)
}

func TestLandingOfALinkThatLoopsEndsAnyway(t *testing.T) {
	root := realTemp(t)
	require.NoError(t, os.Symlink("b.yaml", filepath.Join(root, "a.yaml")))
	require.NoError(t, os.Symlink("a.yaml", filepath.Join(root, "b.yaml")))

	landing, exists := gavelconfig.Landing(filepath.Join(root, "a.yaml"))

	assert.NotEmpty(t, landing)
	assert.False(t, exists)
}

func TestLandingOfAFolderGivenThroughALinkIsTheRealFolder(t *testing.T) {
	root, outside := realTemp(t), realTemp(t)
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "linked")))

	landing, _ := gavelconfig.Landing(filepath.Join(root, "linked"))

	assert.Equal(t, outside, landing)
}

func TestPresentIsTrueForALinkThatGoesNowhere(t *testing.T) {
	root := realTemp(t)
	require.NoError(t, os.Symlink("nowhere", filepath.Join(root, "dangling.yaml")))
	put(t, filepath.Join(root, "a.yaml"), "x")

	assert.True(t, gavelconfig.Present(filepath.Join(root, "dangling.yaml")))
	assert.True(t, gavelconfig.Present(filepath.Join(root, "a.yaml")))
	assert.False(t, gavelconfig.Present(filepath.Join(root, "missing.yaml")))
}

func TestPresentIsTrueForAFileThatCannotBeRead(t *testing.T) {
	root := realTemp(t)
	put(t, filepath.Join(root, "locked.yaml"), "x")
	require.NoError(t, os.Chmod(filepath.Join(root, "locked.yaml"), 0))

	assert.True(t, gavelconfig.Present(filepath.Join(root, "locked.yaml")))
}

func TestReadGivesTheBytesAndThePermissionsOnce(t *testing.T) {
	root := realTemp(t)
	put(t, filepath.Join(root, "a.yaml"), "name: a\n")
	require.NoError(t, os.Chmod(filepath.Join(root, "a.yaml"), 0o640))

	data, perm, err := gavelconfig.Read(filepath.Join(root, "a.yaml"))

	require.NoError(t, err)
	assert.Equal(t, "name: a\n", string(data))
	assert.Equal(t, os.FileMode(0o640), perm)
}

func TestReadNamesTheFileThatCannotBeRead(t *testing.T) {
	_, _, err := gavelconfig.Read(filepath.Join(realTemp(t), "missing.yaml"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing.yaml")
}

func TestStageKeepsTheBytesInAFileOfItsOwnUntilItIsDiscarded(t *testing.T) {
	path, discard, err := gavelconfig.Stage([]byte("name: a\n"))
	require.NoError(t, err)

	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, "name: a\n", string(data))
	assert.Equal(t, "gavel.yaml", filepath.Base(path))

	discard()
	assert.NoFileExists(t, path)
}

func TestPutWritesTheBytesWithThePermissionsGiven(t *testing.T) {
	root := realTemp(t)

	require.NoError(t, gavelconfig.Put(filepath.Join(root, "new", "gavel.yaml"), []byte("name: a\n"), 0o640))

	info, err := os.Stat(filepath.Join(root, "new", "gavel.yaml"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	assert.Equal(t, "name: a\n", string(mustRead(t, filepath.Join(root, "new", "gavel.yaml"))))
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}

func TestReadsAFileThatIsADeclaration(t *testing.T) {
	root := realTemp(t)
	put(t, filepath.Join(root, "gavel.yaml"), minimalConfig)

	assert.True(t, gavelconfig.Reads(filepath.Join(root, "gavel.yaml")))
}

func TestReadsADeclarationThatIsBrokenButStillOne(t *testing.T) {
	root := realTemp(t)
	put(t, filepath.Join(root, "gavel.yaml"), "name: a\nprojects:\n  - name: x\n    unknown_key: 1\n")

	assert.True(t, gavelconfig.Reads(filepath.Join(root, "gavel.yaml")))
}

func TestDoesNotReadAsADeclarationWhatIsNotOne(t *testing.T) {
	root := realTemp(t)
	for name, content := range map[string]string{
		"README.md":           "# readme\n\nSome text.\n",
		"MODULE.bazel":        "module(name = \"x\", version = \"0.0.0\")\n",
		"architecture.yml":    "layers:\n  domain: [\"internal/domain/...\"]\n",
		"baseline.json":       "{\"findings\":[]}\n",
		"list.yaml":           "- name: a\n- projects: b\n",
		"onlyname.yaml":       "name: a\n",
		"gavel.bazelrc":       "build --aspects=//x\n",
		"scalar.yaml":         "projects\n",
		"notyaml.yaml":        "name: [\nprojects: {\n",
		"projectsonly.yaml":   "projects: []\n",
		"nameisnotmap.yaml":   "name: a\nprojects\n",
		"nested.yaml":         "x:\n  name: a\n  projects: []\n",
		"quoted-keys.yaml.md": "\"name\"\n\"projects\"\n",
	} {
		put(t, filepath.Join(root, name), content)

		assert.False(t, gavelconfig.Reads(filepath.Join(root, name)), name)
	}
}

func TestAnEmptyFileReadsAsAFileThatIsToBeFilled(t *testing.T) {
	root := realTemp(t)
	put(t, filepath.Join(root, "empty.tmp"), "")
	put(t, filepath.Join(root, "blank.tmp"), "  \n\n")

	assert.True(t, gavelconfig.Reads(filepath.Join(root, "empty.tmp")))
	assert.True(t, gavelconfig.Reads(filepath.Join(root, "blank.tmp")))
}

func TestDoesNotReadAFileThatIsNotThere(t *testing.T) {
	assert.False(t, gavelconfig.Reads(filepath.Join(realTemp(t), "missing.yaml")))
}
