package postgres

import (
	"encoding/json"
	"fmt"
)

func fileListColumn(files []string) (*string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(files)
	if err != nil {
		return nil, fmt.Errorf("marshal file list: %w", err)
	}
	column := string(encoded)
	return &column, nil
}

func fileListFrom(column *string) ([]string, error) {
	if column == nil {
		return nil, nil
	}
	var files []string
	if err := json.Unmarshal([]byte(*column), &files); err != nil {
		return nil, fmt.Errorf("unmarshal file list: %w", err)
	}
	return files, nil
}
