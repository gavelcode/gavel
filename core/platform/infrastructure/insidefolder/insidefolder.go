package insidefolder

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func Check(root, folder string) error {
	realRoot, err := resolved(root)
	if err != nil {
		return err
	}
	realFolder, err := resolved(folder)
	if err != nil {
		return err
	}
	if within(realRoot, realFolder) {
		return nil
	}
	return fmt.Errorf("%s is outside %s: %s", folder, root, crossing(root, folder, realFolder))
}

func within(root, folder string) bool {
	relative, err := filepath.Rel(root, folder)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func crossing(root, folder, real string) string {
	relative, err := filepath.Rel(root, folder)
	if err != nil || strings.HasPrefix(relative, "..") {
		return "it resolves to " + real
	}
	current := root
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			break
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, followErr := filepath.EvalSymlinks(current)
			if followErr != nil {
				target = real
			}
			return fmt.Sprintf("the link %s leads to %s", current, target)
		}
	}
	return "it resolves to " + real
}

func resolved(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("find the place of %s: %w", path, err)
	}
	rest := ""
	current := absolute
	for {
		real, err := filepath.EvalSymlinks(current)
		if err == nil {
			return filepath.Join(real, rest), nil
		}
		if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return "", fmt.Errorf("follow the links of %s: %w", current, err)
		}
		if info, lstatErr := os.Lstat(current); lstatErr == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("the link %s leads nowhere", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return absolute, nil
		}
		rest = filepath.Join(filepath.Base(current), rest)
		current = parent
	}
}
