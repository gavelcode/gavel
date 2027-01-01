package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

type staging struct {
	root     string
	contents map[string][]byte
	order    []string
}

func newStaging(root string) *staging {
	return &staging{root: root, contents: map[string][]byte{}}
}

func (s *staging) read(relative string) ([]byte, error) {
	if content, staged := s.contents[relative]; staged {
		return content, nil
	}
	data, err := os.ReadFile(filepath.Join(s.root, relative))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", relative, err)
	}
	return data, nil
}

func (s *staging) put(relative string, content []byte) {
	if _, staged := s.contents[relative]; !staged {
		s.order = append(s.order, relative)
	}
	s.contents[relative] = content
}

func (s *staging) changes() []string {
	var changed []string
	for _, relative := range s.order {
		current, err := os.ReadFile(filepath.Join(s.root, relative))
		if err == nil && string(current) == string(s.contents[relative]) {
			continue
		}
		changed = append(changed, relative)
	}
	return changed
}

func (s *staging) refuseWhatCannotBeWritten() error {
	if info, err := os.Stat(filepath.Join(s.root, gavelDir)); err == nil && !info.IsDir() {
		return fmt.Errorf("create %s directory: %s exists and is not a folder", gavelDir, gavelDir)
	}
	for _, relative := range s.changes() {
		if err := writable(filepath.Join(s.root, relative)); err != nil {
			return fmt.Errorf("%s: write %s: %w", stepOf(relative), relative, err)
		}
	}
	return nil
}

func stepOf(relative string) string {
	switch relative {
	case GavelBazelrc, ".bazelrc":
		return "install bazelrc"
	case GavelModule, "MODULE.bazel":
		return "install module"
	}
	return "install lint config filegroup"
}

func (s *staging) write() error {
	if err := os.MkdirAll(filepath.Join(s.root, gavelDir), dirPermission); err != nil {
		return fmt.Errorf("create %s directory: %w", gavelDir, err)
	}
	for _, relative := range s.changes() {
		if err := os.WriteFile(filepath.Join(s.root, relative), s.contents[relative], filePermission); err != nil {
			return fmt.Errorf("write %s: %w", relative, err)
		}
	}
	return nil
}

func writable(path string) error {
	probe := path
	for {
		_, err := os.Stat(probe)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("stat %s: %w", probe, err)
		}
		probe = filepath.Dir(probe)
	}
	if err := syscall.Access(probe, 2); err != nil {
		return &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return nil
}
