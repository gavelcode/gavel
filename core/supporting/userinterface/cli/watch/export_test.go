package watch

import "fmt"

func (fw *FileWatcher) CloseUnderlyingWatcher() error {
	if err := fw.watcher.Close(); err != nil {
		return fmt.Errorf("close underlying watcher: %w", err)
	}
	return nil
}
