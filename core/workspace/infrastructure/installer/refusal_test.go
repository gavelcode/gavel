package installer_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/infrastructure/installer"
)

func treeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		relative, relErr := filepath.Rel(root, path)
		require.NoError(t, relErr)
		info, err := entry.Info()
		require.NoError(t, err)
		if entry.IsDir() {
			found[relative+"/"] = info.Mode().String()
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			data = []byte("unreadable: " + readErr.Error())
		}
		found[relative] = info.Mode().String() + "\n" + string(data)
		return nil
	}))
	return found
}

func TestInstall_RefusesBeforeWritingAnything(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not stop root")
	}
	hindrances := map[string]func(t *testing.T, root string) string{
		"an imported bazelrc that cannot be read": func(t *testing.T, root string) string {
			t.Helper()
			imported := filepath.Join(root, "extra.bazelrc")
			require.NoError(t, os.WriteFile(imported, []byte("build --x\n"), 0o000))
			require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte("import %workspace%/extra.bazelrc\n"), 0o644))
			return "extra.bazelrc"
		},
		"a MODULE.bazel that cannot be written": func(t *testing.T, root string) string {
			t.Helper()
			require.NoError(t, os.Chmod(filepath.Join(root, "MODULE.bazel"), 0o444))
			return "MODULE.bazel"
		},
		"a .bazelrc that cannot be written": func(t *testing.T, root string) string {
			t.Helper()
			require.NoError(t, os.Chmod(filepath.Join(root, ".bazelrc"), 0o444))
			return ".bazelrc"
		},
	}
	for name, hinder := range hindrances {
		t.Run(name, func(t *testing.T) {
			root := setupWorkspace(t, `module(name = "app")`+"\n")
			named := hinder(t, root)
			t.Cleanup(func() {
				for _, file := range []string{"extra.bazelrc", "MODULE.bazel", ".bazelrc"} {
					path := filepath.Join(root, file)
					if _, statErr := os.Lstat(path); statErr == nil {
						require.NoError(t, os.Chmod(path, 0o644))
					}
				}
			})
			before := treeOf(t, root)

			_, err := installer.NewInstaller().Install(root, allOf("go"))

			require.Error(t, err)
			assert.Contains(t, err.Error(), named)
			assert.Equal(t, before, treeOf(t, root))
		})
	}
}

func TestInstall_ReadOnlyFilesThatNeedNoChangeDoNotStopIt(t *testing.T) {
	root := setupWorkspace(t, `module(name = "app")`+"\n")
	_, err := installer.NewInstaller().Install(root, allOf("go"))
	require.NoError(t, err)
	for _, file := range []string{"MODULE.bazel", ".bazelrc", "BUILD.bazel"} {
		require.NoError(t, os.Chmod(filepath.Join(root, file), 0o444))
	}

	_, err = installer.NewInstaller().Install(root, allOf("go"))

	assert.NoError(t, err)
}

func TestInstall_AnImportedBazelrcThatCannotBeReadStopsItEvenWhenTheRegistriesAreSet(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not stop root")
	}
	root := setupWorkspace(t, `module(name = "app")`+"\n")
	imported := filepath.Join(root, "extra.bazelrc")
	require.NoError(t, os.WriteFile(imported, []byte("build --x\n"), 0o000))
	t.Cleanup(func() { require.NoError(t, os.Chmod(imported, 0o644)) })
	require.NoError(t, os.WriteFile(filepath.Join(root, ".bazelrc"), []byte(gavelRegistryLine+"\n"+bcrRegistryLine+"\nimport %workspace%/extra.bazelrc\n"), 0o644))

	_, err := installer.NewInstaller().Install(root, allOf("go"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "extra.bazelrc")
}
