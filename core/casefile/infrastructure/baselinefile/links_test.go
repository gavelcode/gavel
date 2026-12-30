package baselinefile_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func outsideWith(t *testing.T, files map[string]string) string {
	t.Helper()
	outside := filepath.Join(t.TempDir(), "outside")
	require.NoError(t, os.MkdirAll(outside, 0o755))
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(outside, name), []byte(content), 0o644))
	}
	return outside
}

func treeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			found[path] = string(data)
		}
		return nil
	}))
	return found
}

func TestAFolderOfTheProjectThatIsALinkToOutsideIsNeitherReadNorWritten(t *testing.T) {
	env := newFixture(t)
	outside := outsideWith(t, map[string]string{"findings": "mine\n", "coverage": "mine\n", "precious": "keep\n"})
	require.NoError(t, os.MkdirAll(filepath.Join(env.workspace, ".gavel", "baseline"), 0o755))
	require.NoError(t, os.Symlink(outside, env.dir()))
	before := treeOf(t, outside)
	repo := env.repository()

	_, findErr := env.find(t, repo, "main")
	saveErr := env.seed(t, repo, "main", plain([]string{"fp1"}, nil))

	require.Error(t, findErr)
	require.Error(t, saveErr)
	assert.Contains(t, findErr.Error(), env.dir())
	assert.Contains(t, saveErr.Error(), env.dir())
	assert.Equal(t, before, treeOf(t, outside))
}

func TestTheGavelFolderAndTheBaselineFolderMayThemselvesBeLinks(t *testing.T) {
	for name, link := range map[string]func(t *testing.T, workspace, real string){
		"the gavel folder": func(t *testing.T, workspace, real string) {
			t.Helper()
			require.NoError(t, os.MkdirAll(filepath.Join(real, "baseline"), 0o755))
			require.NoError(t, os.Symlink(real, filepath.Join(workspace, ".gavel")))
		},
		"the baseline folder": func(t *testing.T, workspace, real string) {
			t.Helper()
			require.NoError(t, os.MkdirAll(real, 0o755))
			require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
			require.NoError(t, os.Symlink(real, filepath.Join(workspace, ".gavel", "baseline")))
		},
	} {
		env := newFixture(t)
		link(t, env.workspace, filepath.Join(t.TempDir(), "kept-elsewhere"))

		require.NoError(t, env.seed(t, env.repository(), "main", plain([]string{"fp1"}, nil)), name)

		assert.Equal(t, "fp1\n", env.read(t, "findings"), name)
		_, err := env.find(t, env.repository(), "main")
		assert.NoError(t, err, name)
	}
}
