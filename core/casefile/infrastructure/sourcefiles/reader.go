package sourcefiles

import (
	"errors"
	"fmt"
	"io"
	"os"
)

var errNotRegular = errors.New("not a regular file")

type Reader struct{}

func NewReader() Reader {
	return Reader{}
}

func (Reader) ReadSource(workspace, path string) ([]byte, error) {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, fmt.Errorf("open workspace: %w", err)
	}
	defer func() { _ = root.Close() }()

	file, err := root.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read source %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("read source %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("read source %s: %w", path, errNotRegular)
	}
	content, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read source %s: %w", path, err)
	}
	return content, nil
}
