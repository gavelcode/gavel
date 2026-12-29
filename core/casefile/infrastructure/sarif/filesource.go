package sarif

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

type FileSourceReader struct {
	workspace string
}

func NewFileSourceReader(workspace string) *FileSourceReader {
	return &FileSourceReader{workspace: workspace}
}

func (r *FileSourceReader) ReadLine(filePath string, line int) (text string, err error) {
	if line <= 0 {
		return "", fmt.Errorf("%w: line must be positive, got %d", ErrNoSuchLine, line)
	}
	root, err := os.OpenRoot(r.workspace)
	if err != nil {
		return "", fmt.Errorf("open the workspace %s: %w", r.workspace, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	file, err := openRegular(root, filePath)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	reader := bufio.NewReader(file)
	for current := 1; ; current++ {
		kept, found, err := nextLine(reader, current == line)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", filePath, err)
		}
		if !found {
			return "", fmt.Errorf("%w: line %d of %s, which has %d", ErrNoSuchLine, line, filePath, current-1)
		}
		if current == line {
			return string(bytes.TrimSpace(kept)), nil
		}
	}
}

func openRegular(root *os.Root, filePath string) (*os.File, error) {
	info, err := root.Stat(filePath)
	if err != nil {
		return nil, notInTheWorkspace(filePath, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file of the workspace: %w", filePath, fs.ErrNotExist)
	}
	file, err := root.Open(filePath)
	if err != nil {
		return nil, notInTheWorkspace(filePath, err)
	}
	return file, nil
}

func notInTheWorkspace(filePath string, err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) && pathErr.Err != nil && pathErr.Err.Error() == escapesTheRoot {
		return fmt.Errorf("%s is outside the workspace: %w", filePath, fs.ErrNotExist)
	}
	return fmt.Errorf("open %s: %w", filePath, err)
}

const (
	escapesTheRoot = "path escapes from parent"
	maxKeptLine    = 1 << 20
)

func nextLine(reader *bufio.Reader, keep bool) ([]byte, bool, error) {
	var kept []byte
	consumed := false
	for {
		chunk, err := reader.ReadSlice('\n')
		if len(chunk) > 0 {
			consumed = true
		}
		if keep && len(kept) < maxKeptLine {
			kept = append(kept, chunk[:min(len(chunk), maxKeptLine-len(kept))]...)
		}
		switch {
		case err == nil:
			return kept, true, nil
		case errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF):
			return kept, consumed, nil
		default:
			return nil, false, fmt.Errorf("read a line: %w", err)
		}
	}
}
