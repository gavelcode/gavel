package e2ebazel

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	DefaultLimit = 2 * time.Minute
	killDelay    = 5 * time.Second
)

type Bazel struct {
	limit time.Duration
}

func New(limit time.Duration) *Bazel {
	if limit <= 0 {
		panic("e2ebazel: the time limit of a command must be positive")
	}
	return &Bazel{limit: limit}
}

func (b *Bazel) run(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), b.limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bazel", args...)
	cmd.Dir = dir
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = killDelay
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("bazel %s in %s did not finish within %s: another Bazel command may be using that folder", strings.Join(args, " "), dir, b.limit)
	}
	if err != nil {
		return nil, fmt.Errorf("bazel %s in %s: %w\n%s", strings.Join(args, " "), dir, err, stderr.String())
	}
	return out, nil
}

func (b *Bazel) outputBaseOf(askFrom, workspace string) (string, error) {
	asked, err := b.run(askFrom, "info", "output_base")
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", workspace, err)
	}
	digest := md5.Sum([]byte(real))
	return filepath.Join(filepath.Dir(strings.TrimSpace(string(asked))), hex.EncodeToString(digest[:])), nil
}

func (b *Bazel) Expunge(askFrom, workspace string) error {
	base, err := b.outputBaseOf(askFrom, workspace)
	if err != nil {
		return err
	}
	if _, err := os.Stat(base); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if _, err := b.run(workspace, "clean", "--expunge"); err != nil {
		return err
	}
	if _, err := os.Stat(base); err == nil {
		return fmt.Errorf("the output base %s of %s is still there after bazel clean --expunge", base, workspace)
	}
	return nil
}

func (b *Bazel) ExpungeWhenDone(t testing.TB, askFrom, workspace string) {
	t.Helper()
	t.Cleanup(func() {
		if err := b.Expunge(askFrom, workspace); err != nil {
			t.Error(err)
		}
	})
}

type DiskCache struct {
	dir string
}

func NewDiskCache() (*DiskCache, error) {
	dir, err := os.MkdirTemp("", "gavel-e2e-disk-cache-")
	if err != nil {
		return nil, fmt.Errorf("create the disk cache of the run: %w", err)
	}
	return &DiskCache{dir: dir}, nil
}

func (c *DiskCache) Dir() string {
	return c.dir
}

func (c *DiskCache) Use(workspace string) error {
	rc, err := os.OpenFile(filepath.Join(workspace, ".bazelrc"), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("open the .bazelrc of %s: %w", workspace, err)
	}
	if _, err := rc.WriteString("build --disk_cache=" + c.dir + "\n"); err != nil {
		return errors.Join(fmt.Errorf("write the disk cache to the .bazelrc of %s: %w", workspace, err), rc.Close())
	}
	if err := rc.Close(); err != nil {
		return fmt.Errorf("close the .bazelrc of %s: %w", workspace, err)
	}
	return nil
}

func (c *DiskCache) Remove() error {
	if err := os.RemoveAll(c.dir); err != nil {
		return fmt.Errorf("remove the disk cache %s of the run: %w", c.dir, err)
	}
	return nil
}

func CheckLeftover(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("look at %s: %w", path, err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to use %s: it is not a real folder (a link or a file), so it was not left by an earlier run", path)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("refusing to use %s: others can write in it (mode %o), so it was not left by an earlier run", path, info.Mode().Perm())
	}
	return nil
}

func PrivateFolder(name string) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find the user cache folder: %w", err)
	}
	path := filepath.Join(base, name)
	if err := CheckLeftover(path); err != nil {
		return "", err
	}
	return path, nil
}
