package e2ebazel_test

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/internal/e2ebazel"
)

func fakeBazel(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "bazel"), []byte("#!/bin/sh\n"+script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func outputBaseOfFake(t *testing.T, bases, workspace string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)
	digest := md5.Sum([]byte(real))
	return filepath.Join(bases, hex.EncodeToString(digest[:]))
}

func TestDiskCacheLivesInItsOwnFolderAndGoesAway(t *testing.T) {
	cache, err := e2ebazel.NewDiskCache()
	require.NoError(t, err)
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".bazelrc"), []byte("common --x\n"), 0o600))

	require.NoError(t, cache.Use(workspace))

	rc, err := os.ReadFile(filepath.Join(workspace, ".bazelrc"))
	require.NoError(t, err)
	assert.Contains(t, string(rc), "common --x\n")
	assert.Contains(t, string(rc), "build --disk_cache="+cache.Dir()+"\n")
	require.DirExists(t, cache.Dir())
	require.NoError(t, cache.Remove())
	assert.NoDirExists(t, cache.Dir())
}

func TestDiskCacheSaysWhenItCannotBeRemoved(t *testing.T) {
	cache, err := e2ebazel.NewDiskCache()
	require.NoError(t, err)
	locked := filepath.Join(cache.Dir(), "locked")
	require.NoError(t, os.Mkdir(locked, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(locked, "kept"), []byte("x"), 0o600))
	require.NoError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() {
		require.NoError(t, os.Chmod(locked, 0o755))
		require.NoError(t, os.RemoveAll(cache.Dir()))
	})

	err = cache.Remove()

	require.ErrorContains(t, err, cache.Dir())
}

func TestExpungeDoesNothingWhenTheWorkspaceLeftNoOutputBase(t *testing.T) {
	bases := t.TempDir()
	workspace := t.TempDir()
	fakeBazel(t, `case "$1" in info) echo "`+filepath.Join(bases, "anything")+`";; *) echo "unexpected $@" >&2; exit 9;; esac`)

	require.NoError(t, e2ebazel.New(e2ebazel.DefaultLimit).Expunge(t.TempDir(), workspace))
}

func TestExpungeCleansTheOutputBaseOfTheWorkspace(t *testing.T) {
	bases := t.TempDir()
	workspace := t.TempDir()
	base := outputBaseOfFake(t, bases, workspace)
	require.NoError(t, os.MkdirAll(base, 0o755))
	fakeBazel(t, `case "$1" in info) echo "`+filepath.Join(bases, "anything")+`";; clean) rm -rf "`+base+`";; esac`)

	require.NoError(t, e2ebazel.New(e2ebazel.DefaultLimit).Expunge(t.TempDir(), workspace))
	assert.NoDirExists(t, base)
}

func TestExpungeSaysWhenTheOutputBaseIsStillThere(t *testing.T) {
	bases := t.TempDir()
	workspace := t.TempDir()
	base := outputBaseOfFake(t, bases, workspace)
	require.NoError(t, os.MkdirAll(base, 0o755))
	fakeBazel(t, `case "$1" in info) echo "`+filepath.Join(bases, "anything")+`";; esac`)

	err := e2ebazel.New(e2ebazel.DefaultLimit).Expunge(t.TempDir(), workspace)

	require.ErrorContains(t, err, base)
}

func TestExpungeFailsInsteadOfWaitingWhenAnotherBazelCommandHoldsTheFolder(t *testing.T) {
	bases := t.TempDir()
	workspace := t.TempDir()
	base := outputBaseOfFake(t, bases, workspace)
	require.NoError(t, os.MkdirAll(base, 0o755))
	fakeBazel(t, `case "$1" in info) echo "`+filepath.Join(bases, "anything")+`";; clean) sleep 30;; esac`)
	started := time.Now()

	err := e2ebazel.New(300*time.Millisecond).Expunge(t.TempDir(), workspace)

	require.Error(t, err)
	assert.Contains(t, err.Error(), workspace)
	assert.Contains(t, err.Error(), "another Bazel command")
	assert.Less(t, time.Since(started), 20*time.Second)
}

func TestCheckLeftoverAcceptsAFolderOnlyItsOwnerCanWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "left")
	require.NoError(t, os.Mkdir(dir, 0o700))

	require.NoError(t, e2ebazel.CheckLeftover(dir))
}

func TestCheckLeftoverAcceptsNothingThere(t *testing.T) {
	require.NoError(t, e2ebazel.CheckLeftover(filepath.Join(t.TempDir(), "absent")))
}

func TestCheckLeftoverRefusesALink(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "left")
	require.NoError(t, os.Symlink(target, link))

	err := e2ebazel.CheckLeftover(link)

	require.ErrorContains(t, err, link)
	require.ErrorContains(t, err, "not a real folder")
}

func TestCheckLeftoverRefusesAFileThatIsNotAFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "left")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

	require.ErrorContains(t, e2ebazel.CheckLeftover(file), "not a real folder")
}

func TestCheckLeftoverRefusesAFolderOthersCanWrite(t *testing.T) {
	for name, mode := range map[string]os.FileMode{"group": 0o770, "everyone": 0o707} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "left")
			require.NoError(t, os.Mkdir(dir, 0o700))
			require.NoError(t, os.Chmod(dir, mode))

			err := e2ebazel.CheckLeftover(dir)

			require.ErrorContains(t, err, dir)
			require.ErrorContains(t, err, "others can write")
		})
	}
}

func TestPrivateFolderIsNamedDirectlyInTheUserCacheFolder(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	base, err := os.UserCacheDir()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(base, 0o700))

	dir, err := e2ebazel.PrivateFolder("gavel-e2e-test")

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(base, "gavel-e2e-test"), dir)
}

func TestPrivateFolderRefusesALeftoverThatIsALink(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	base, err := os.UserCacheDir()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(base, 0o700))
	require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(base, "gavel-e2e-test")))

	_, err = e2ebazel.PrivateFolder("gavel-e2e-test")

	require.ErrorContains(t, err, "not a real folder")
}
