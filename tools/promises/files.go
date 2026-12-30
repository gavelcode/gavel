package promises

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

type files interface {
	names(dir string) ([]string, error)
	read(file string) ([]byte, error)
}

type diskFiles struct {
	root string
}

func (disk diskFiles) location(file string) string {
	return filepath.Join(disk.root, filepath.FromSlash(file))
}

func (disk diskFiles) names(dir string) ([]string, error) {
	entries, err := os.ReadDir(disk.location(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("listing %s: %w", dir, err)
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.Name())
	}
	return out, nil
}

func (disk diskFiles) read(file string) ([]byte, error) {
	data, err := os.ReadFile(disk.location(file))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", file, err)
	}
	return data, nil
}

type gitRunner func(args ...string) (string, error)

type revisionFiles struct {
	git      gitRunner
	revision string
}

func newGitRunner(ctx context.Context, repository string) gitRunner {
	return func(args ...string) (string, error) {
		full := append([]string{"-C", repository}, args...)
		out, err := exec.CommandContext(ctx, "git", full...).Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
		}
		return string(out), nil
	}
}

func (past revisionFiles) listing(file string, recursive bool) ([]string, error) {
	args := []string{"ls-tree", "--name-only"}
	if recursive {
		args = append(args, "-r")
	}
	out, err := past.git(append(args, past.revision, "--", file)...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

func (past revisionFiles) names(dir string) ([]string, error) {
	listed, err := past.listing(dir, true)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(listed))
	for _, file := range listed {
		if path.Dir(file) == dir {
			out = append(out, path.Base(file))
		}
	}
	return out, nil
}

func (past revisionFiles) read(file string) ([]byte, error) {
	listed, err := past.listing(file, false)
	if err != nil {
		return nil, err
	}
	if len(listed) == 0 {
		return nil, fmt.Errorf("%s is not in revision %s: %w", file, past.revision, fs.ErrNotExist)
	}
	out, err := past.git("show", past.revision+":"+file)
	return []byte(out), err
}
