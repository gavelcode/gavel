package contextmap

import (
	"fmt"
	"os"
	"path/filepath"
)

const repairCommand = "make context-map-gen"

func readInRepository(repository, path string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(repository, filepath.FromSlash(path)))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return data, nil
}

func loadMap(repository string) (Map, []string, []string) {
	data, err := readInRepository(repository, MapPath)
	if err != nil {
		return Map{}, []string{fmt.Sprintf("%s cannot be read: %v", MapPath, err)}, nil
	}
	contextMap, structural := Parse(data)
	if len(structural) > 0 {
		return contextMap, structural, nil
	}
	return contextMap, nil, Validate(contextMap)
}

func CheckMap(repository string) []string {
	contextMap, structural, semantic := loadMap(repository)
	if len(structural) > 0 {
		return structural
	}
	return append(semantic, checkDrawing(repository, contextMap)...)
}

func checkDrawing(repository string, contextMap Map) []string {
	written, err := readInRepository(repository, DrawingPath)
	if err != nil {
		return []string{fmt.Sprintf("%s does not exist: run `%s`", DrawingPath, repairCommand)}
	}
	if string(written) != Draw(contextMap) {
		return []string{fmt.Sprintf("%s is not what the map says: run `%s`", DrawingPath, repairCommand)}
	}
	return nil
}
