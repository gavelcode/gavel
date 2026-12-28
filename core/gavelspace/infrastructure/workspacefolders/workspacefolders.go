package workspacefolders

import (
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/initworkspace"
)

const workspaceRoot = "."

var skipped = map[string]bool{".git": true, "node_modules": true}

type Walk struct {
	workspace string
	err       error
	real      string
	linked    map[string]bool
	links     []link
	belowLink bool
}

type link struct {
	folder string
	real   string
	nested bool
}

func In(workspace string) *Walk {
	return &Walk{workspace: workspace}
}

func (w *Walk) Folders() iter.Seq[string] {
	return func(yield func(string) bool) {
		w.err = nil
		w.linked = map[string]bool{}
		w.links = nil
		w.belowLink = false
		realRoot, err := filepath.EvalSymlinks(w.workspace)
		if err != nil {
			w.err = fmt.Errorf("read folder %q of the workspace: %w", workspaceRoot, err)
			return
		}
		w.real = realRoot
		if !w.visit(workspaceRoot, realRoot, true, yield) {
			return
		}
		for len(w.links) > 0 {
			next := w.links[0]
			w.links = w.links[1:]
			if next.nested && w.linked[next.real] {
				continue
			}
			w.linked[next.real] = true
			w.belowLink = true
			if !w.visit(next.folder, next.real, false, yield) {
				return
			}
		}
	}
}

func (w *Walk) Err() error { return w.err }

func (w *Walk) remember(err error) {
	if w.err == nil {
		w.err = err
	}
}

func (w *Walk) visit(folder, real string, root bool, yield func(string) bool) bool {
	entries, err := os.ReadDir(filepath.Join(w.workspace, filepath.FromSlash(folder)))
	if err != nil {
		if root || !errors.Is(err, fs.ErrNotExist) {
			w.remember(fmt.Errorf("read folder %q of the workspace: %w", folder, err))
		}
		return true
	}
	if holdsFile(entries) && !yield(folder) {
		return false
	}
	for _, entry := range entries {
		if skipped[entry.Name()] {
			continue
		}
		switch {
		case entry.IsDir():
			if !w.visit(path.Join(folder, entry.Name()), filepath.Join(real, entry.Name()), false, yield) {
				return false
			}
		case entry.Type()&fs.ModeSymlink != 0:
			w.queue(path.Join(folder, entry.Name()))
		}
	}
	return true
}

func (w *Walk) queue(folder string) {
	target, err := filepath.EvalSymlinks(filepath.Join(w.workspace, filepath.FromSlash(folder)))
	if err != nil {
		return
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() || !inside(w.real, target) {
		return
	}
	w.links = append(w.links, link{folder: folder, real: target, nested: w.belowLink})
}

func inside(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func holdsFile(entries []fs.DirEntry) bool {
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			return true
		}
	}
	return false
}

type Source struct{}

func NewSource() *Source { return &Source{} }

func (*Source) Walk(workspace string) initworkspace.FolderWalk { return In(workspace) }
