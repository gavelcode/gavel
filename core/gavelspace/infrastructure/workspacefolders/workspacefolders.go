package workspacefolders

import (
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path"
	"path/filepath"
)

const workspaceRoot = "."

var skipped = map[string]bool{".git": true, "node_modules": true}

type Walk struct {
	workspace string
	err       error
}

func In(workspace string) *Walk {
	return &Walk{workspace: workspace}
}

func (w *Walk) Folders() iter.Seq[string] {
	return func(yield func(string) bool) {
		w.err = nil
		w.visit(workspaceRoot, yield)
	}
}

func (w *Walk) Err() error { return w.err }

func (w *Walk) visit(folder string, yield func(string) bool) bool {
	entries, err := os.ReadDir(filepath.Join(w.workspace, filepath.FromSlash(folder)))
	if err != nil {
		w.err = fmt.Errorf("read folder %q of the workspace: %w", folder, err)
		return false
	}
	if holdsFile(entries) && !yield(folder) {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() || skipped[entry.Name()] {
			continue
		}
		if !w.visit(path.Join(folder, entry.Name()), yield) {
			return false
		}
	}
	return true
}

func holdsFile(entries []fs.DirEntry) bool {
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			return true
		}
	}
	return false
}
