package watch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

type FileWatcher struct {
	watcher  *fsnotify.Watcher
	root     string
	debounce time.Duration
	onChange func(context.Context, []string) error
	onStart  func() error
	onLost   func(error) error
	log      *slog.Logger
}

func NewFileWatcher(root string, debounce time.Duration, onChange func(context.Context, []string) error, log *slog.Logger) (*FileWatcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create file watcher: %w", err)
	}
	return &FileWatcher{watcher: w, root: root, debounce: debounce, onChange: onChange, log: log}, nil
}

func (fw *FileWatcher) Run(ctx context.Context) error {
	if err := fw.addRecursive(ctx, fw.root); err != nil {
		return err
	}
	if fw.onStart != nil {
		if err := fw.onStart(); err != nil {
			return fw.closeAfter(err)
		}
	}

	pending := make(map[string]struct{})
	timer := time.NewTimer(0)
	if !timer.Stop() {
		<-timer.C
	}
	armed := false

	for {
		select {
		case <-ctx.Done():
			timer.Stop()
			return fw.closeAfter(nil)

		case <-timer.C:
			armed = false
			files := make([]string, 0, len(pending))
			for f := range pending {
				files = append(files, f)
			}
			pending = make(map[string]struct{})
			if len(files) > 0 {
				if err := fw.onChange(ctx, files); err != nil {
					timer.Stop()
					return fw.closeAfter(err)
				}
			}

		case event, ok := <-fw.watcher.Events:
			if !ok {
				return fw.closedUnexpectedly(ctx)
			}
			if shouldIgnore(event.Name, fw.root) {
				continue
			}
			if event.Op&fsnotify.Create != 0 {
				for _, f := range fw.tryAddDirectory(event.Name) {
					pending[f] = struct{}{}
				}
			}
			pending[event.Name] = struct{}{}
			if !armed {
				timer.Reset(fw.debounce)
				armed = true
			}

		case err, ok := <-fw.watcher.Errors:
			if !ok {
				return fw.closedUnexpectedly(ctx)
			}
			fw.log.WarnContext(ctx, "watcher error", "err", err)
			if fw.onLost != nil {
				if reportErr := fw.onLost(err); reportErr != nil {
					timer.Stop()
					return fw.closeAfter(reportErr)
				}
			}
		}
	}
}

func (fw *FileWatcher) closedUnexpectedly(ctx context.Context) error {
	if ctx.Err() != nil {
		return fw.closeAfter(nil)
	}
	return fw.closeAfter(errors.New("the file watcher stopped delivering events"))
}

func (fw *FileWatcher) closeAfter(cause error) error {
	closeErr := fw.watcher.Close()
	if cause != nil {
		return cause
	}
	if closeErr != nil {
		return fmt.Errorf("close file watcher: %w", closeErr)
	}
	return nil
}

func (fw *FileWatcher) addRecursive(ctx context.Context, root string) error {
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			fw.log.WarnContext(ctx, "skipping unreadable path", "path", path, "err", err)
			return nil
		}
		if entry.IsDir() {
			if path != root && shouldIgnoreDir(entry.Name()) {
				return filepath.SkipDir
			}
			return fw.watcher.Add(path)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("watch %s: %w", root, err)
	}
	return nil
}

func (fw *FileWatcher) tryAddDirectory(path string) []string {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || shouldIgnoreDir(info.Name()) {
		return nil
	}
	if err := fw.watcher.Add(path); err != nil {
		fw.log.Debug("failed to watch new directory", "path", path, "err", err)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		fw.log.Debug("failed to read new directory", "path", path, "err", err)
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		child := filepath.Join(path, entry.Name())
		if entry.IsDir() {
			files = append(files, fw.tryAddDirectory(child)...)
			continue
		}
		if !shouldIgnoreDir(entry.Name()) {
			files = append(files, child)
		}
	}
	return files
}

func shouldIgnore(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return true
	}
	parts := strings.Split(rel, string(filepath.Separator))
	for _, p := range parts {
		if shouldIgnoreDir(p) {
			return true
		}
	}
	return false
}

func shouldIgnoreDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if strings.HasPrefix(name, "bazel-") {
		return true
	}
	return name == "node_modules"
}
