package watch

import "fmt"

func (fw *FileWatcher) CloseUnderlyingWatcher() error {
	if err := fw.watcher.Close(); err != nil {
		return fmt.Errorf("close underlying watcher: %w", err)
	}
	return nil
}

func (fw *FileWatcher) SendWatcherError(err error) {
	fw.watcher.Errors <- err
}

func (fw *FileWatcher) OnLost(report func(error) error) {
	fw.onLost = report
}

var StopReason = stopReason
