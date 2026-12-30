package gavelconfig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

func Landing(path string) (string, bool) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		absolute = path
	}
	landing := resolvedAsFarAsItGoes(absolute)
	_, statErr := os.Stat(landing)
	return landing, statErr == nil
}

const linksFollowed = 40

func resolvedAsFarAsItGoes(path string) string {
	return resolveFollowing(path, linksFollowed)
}

func resolveFollowing(path string, budget int) string {
	var rest []string
	for current := path; ; {
		if real, err := filepath.EvalSymlinks(current); err == nil {
			return filepath.Join(append([]string{real}, rest...)...)
		}
		if target, ok := danglingTarget(current); ok && budget > 0 {
			return filepath.Join(append([]string{resolveFollowing(target, budget-1)}, rest...)...)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return path
		}
		rest = append([]string{filepath.Base(current)}, rest...)
		current = parent
	}
}

func danglingTarget(path string) (string, bool) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return "", false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(resolveFollowing(filepath.Dir(path), 0), target)
	}
	return filepath.Clean(target), true
}

func Present(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func Read(path string) ([]byte, fs.FileMode, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("read %s: %w", path, err)
	}
	info, statErr := file.Stat()
	data, readErr := io.ReadAll(file)
	if err := errors.Join(statErr, readErr, file.Close()); err != nil {
		return nil, 0, fmt.Errorf("read %s: %w", path, err)
	}
	return data, info.Mode().Perm(), nil
}

func Stage(data []byte) (string, func(), error) {
	folder, err := os.MkdirTemp("", "gavel-declaration-*")
	if err != nil {
		return "", nil, fmt.Errorf("keep the declaration to read it: %w", err)
	}
	discard := func() {
		if err := os.RemoveAll(folder); err != nil {
			return
		}
	}
	path := filepath.Join(folder, "gavel.yaml")
	if err := os.WriteFile(path, data, ownerReadWrite); err != nil {
		discard()
		return "", nil, fmt.Errorf("keep the declaration to read it: %w", err)
	}
	return path, discard, nil
}

func Put(path string, data []byte, perm fs.FileMode) error {
	return replaceFile(path, data, perm)
}

func Reads(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return true
	}
	if _, err := Parse(data); err == nil {
		return true
	}
	var top map[string]yaml.Node
	if err := yaml.Unmarshal(data, &top); err != nil {
		return false
	}
	_, named := top["name"]
	projects, listed := top["projects"]
	return named && listed && projects.Kind == yaml.SequenceNode
}
