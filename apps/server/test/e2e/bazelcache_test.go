//go:build e2e

package e2e_test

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

	"github.com/stretchr/testify/require"
)

func outputBaseOf(askFrom, workspace string) (string, error) {
	ask := exec.CommandContext(context.Background(), "bazel", "info", "output_base")
	ask.Dir = askFrom
	var stderr bytes.Buffer
	ask.Stderr = &stderr
	askedBase, err := ask.Output()
	if err != nil {
		return "", fmt.Errorf("ask bazel for its output base: %w\n%s", err, stderr.String())
	}
	real, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", workspace, err)
	}
	digest := md5.Sum([]byte(real))
	return filepath.Join(filepath.Dir(strings.TrimSpace(string(askedBase))), hex.EncodeToString(digest[:])), nil
}

func expunge(askFrom, workspace string) error {
	base, err := outputBaseOf(askFrom, workspace)
	if err != nil {
		return err
	}
	if _, err := os.Stat(base); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	clean := exec.CommandContext(context.Background(), "bazel", "clean", "--expunge")
	clean.Dir = workspace
	if out, err := clean.CombinedOutput(); err != nil {
		return fmt.Errorf("bazel clean --expunge in %s: %w\n%s", workspace, err, out)
	}
	if _, err := os.Stat(base); err == nil {
		return fmt.Errorf("the output base %s of %s is still there after bazel clean --expunge", base, workspace)
	}
	return nil
}

func expungeWhenDone(t *testing.T, workspace string) {
	t.Helper()
	askFrom := projectRoot(t)
	t.Cleanup(func() { require.NoError(t, expunge(askFrom, workspace)) })
}

func useSharedDiskCache(workspace string) error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("find the user cache directory: %w", err)
	}
	rc, err := os.OpenFile(filepath.Join(workspace, ".bazelrc"), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("open the .bazelrc of %s: %w", workspace, err)
	}
	line := "build --disk_cache=" + filepath.Join(cache, "gavel-e2e", "disk-cache") + "\n"
	if _, err := rc.WriteString(line); err != nil {
		return errors.Join(fmt.Errorf("write the disk cache to the .bazelrc of %s: %w", workspace, err), rc.Close())
	}
	if err := rc.Close(); err != nil {
		return fmt.Errorf("close the .bazelrc of %s: %w", workspace, err)
	}
	return nil
}
