package sourcefiles

import (
	"fmt"
	"os"
	"path/filepath"
)

type Reader struct{}

func NewReader() Reader {
	return Reader{}
}

func (Reader) ReadSource(workspace, path string) ([]byte, error) {
	content, err := os.ReadFile(filepath.Join(workspace, path))
	if err != nil {
		return nil, fmt.Errorf("read source %s: %w", path, err)
	}
	return content, nil
}
