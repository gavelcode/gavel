package sarif

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type FileSourceReader struct {
	workspace string
}

func NewFileSourceReader(workspace string) *FileSourceReader {
	return &FileSourceReader{workspace: workspace}
}

func (r *FileSourceReader) ReadLine(filePath string, line int) (string, error) {
	if line <= 0 {
		return "", fmt.Errorf("%w: line must be positive, got %d", ErrNoSuchLine, line)
	}
	file, err := os.Open(filepath.Join(r.workspace, filePath))
	if err != nil {
		return "", fmt.Errorf("open %s: %w", filePath, err)
	}
	defer func() { _ = file.Close() }()

	reader := bufio.NewReader(file)
	for current := 1; ; current++ {
		text, found, err := nextLine(reader, current == line)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", filePath, err)
		}
		if !found {
			return "", fmt.Errorf("%w: line %d of %s, which has %d", ErrNoSuchLine, line, filePath, current-1)
		}
		if current == line {
			return string(bytes.TrimSpace(text)), nil
		}
	}
}

func nextLine(reader *bufio.Reader, keep bool) ([]byte, bool, error) {
	var kept []byte
	consumed := false
	for {
		chunk, err := reader.ReadSlice('\n')
		if len(chunk) > 0 {
			consumed = true
		}
		if keep {
			kept = append(kept, chunk...)
		}
		switch {
		case err == nil:
			return kept, true, nil
		case errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF):
			return kept, consumed, nil
		default:
			return nil, false, err
		}
	}
}
