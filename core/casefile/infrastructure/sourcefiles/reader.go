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

func (Reader) ReadSource(workspace, path string) (content []byte, err error) {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, fmt.Errorf("open workspace: %w", err)
	}
	defer closeAll(root, &err)

	info, err := root.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("read source %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("read source %s: %w", path, errNotRegular)
	}

	file, err := root.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read source %s: %w", path, err)
	}
	defer closeAll(file, &err)
	content, err = io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read source %s: %w", path, err)
	}
	return content, nil
}

func closeAll(closer io.Closer, err *error) {
	if closeErr := closer.Close(); closeErr != nil && *err == nil {
		*err = fmt.Errorf("close source: %w", closeErr)
	}
}
