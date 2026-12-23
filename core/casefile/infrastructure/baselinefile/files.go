package baselinefile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

const (
	dirPermission  = 0o755
	filePermission = 0o644
)

type fileCoverageJSON struct {
	FilePath  string `json:"file_path"`
	Covered   []int  `json:"covered"`
	Uncovered []int  `json:"uncovered,omitempty"`
}

type coverageJSON struct {
	Percent float64            `json:"percent"`
	ByFile  []fileCoverageJSON `json:"by_file"`
}

func baselineDir(workspace, projectName string) string {
	return filepath.Join(workspace, ".gavel", "baseline", projectName)
}

func readFiles(workspace, projectName string) (standing.Standing, bool) {
	dir := baselineDir(workspace, projectName)
	fingerprints, hasFindings := readLines(filepath.Join(dir, "findings"))
	violationIDs, hasArchitecture := readLines(filepath.Join(dir, "architecture"))
	percent, files, hasPercent := readCoverageJSON(filepath.Join(dir, "coverage.json"))
	if !hasPercent {
		percent, hasPercent = readCoverage(filepath.Join(dir, "coverage"))
	}
	if !hasFindings && !hasArchitecture && !hasPercent {
		return standing.Standing{}, false
	}
	violations := standing.UnknownViolations()
	if hasArchitecture {
		violations = standing.KnownViolations(violationIDs)
	}
	coverage := standing.Unmeasured()
	if hasPercent {
		if measured, err := standing.NewCoverage(percent, files); err == nil {
			coverage = measured
		}
	}
	return standing.New(fingerprints, violations, coverage), true
}

func writeFiles(workspace, projectName string, toWrite standing.Standing) error {
	dir := baselineDir(workspace, projectName)
	if err := os.MkdirAll(dir, dirPermission); err != nil {
		return fmt.Errorf("create baseline directory: %w", err)
	}
	if toWrite.IsEmpty() {
		if err := removeIfExists(filepath.Join(dir, "findings")); err != nil {
			return fmt.Errorf("write findings: %w", err)
		}
	} else if err := writeLines(filepath.Join(dir, "findings"), toWrite.Fingerprints()); err != nil {
		return fmt.Errorf("write findings: %w", err)
	}
	if err := writeKnownLines(filepath.Join(dir, "architecture"), toWrite.ViolationIDs(), toWrite.Violations().IsKnown()); err != nil {
		return fmt.Errorf("write architecture: %w", err)
	}
	percent, measured := toWrite.Coverage().Percent()
	if err := writeOrClearCoverage(filepath.Join(dir, "coverage"), percent, measured); err != nil {
		return fmt.Errorf("write coverage: %w", err)
	}
	if err := writeOrClearFileCoverage(filepath.Join(dir, "coverage.json"), percent, toWrite.Coverage().Files()); err != nil {
		return fmt.Errorf("write coverage by file: %w", err)
	}
	return nil
}

func writeKnownLines(path string, values []string, known bool) error {
	if !known {
		return removeIfExists(path)
	}
	return writeLines(path, values)
}

func writeLines(path string, values []string) error {
	if len(values) == 0 {
		if err := os.WriteFile(path, nil, filePermission); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		return nil
	}
	sorted := make([]string, len(values))
	copy(sorted, values)
	sort.Strings(sorted)
	content := strings.Join(sorted, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), filePermission); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func writeOrClearCoverage(path string, percent float64, measured bool) error {
	if !measured {
		return removeIfExists(path)
	}
	content := fmt.Sprintf("%g\n", percent)
	if err := os.WriteFile(path, []byte(content), filePermission); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func writeOrClearFileCoverage(path string, percent float64, files []standing.FileCoverage) error {
	if len(files) == 0 {
		return removeIfExists(path)
	}
	byFile := make([]fileCoverageJSON, 0, len(files))
	for _, file := range files {
		byFile = append(byFile, fileCoverageJSON{FilePath: file.Path(), Covered: file.Covered(), Uncovered: file.Uncovered()})
	}
	data, err := json.Marshal(coverageJSON{Percent: percent, ByFile: byFile})
	if err != nil {
		return fmt.Errorf("encode coverage by file: %w", err)
	}
	if err := os.WriteFile(path, data, filePermission); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

func readCoverageJSON(path string) (float64, []standing.FileCoverage, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, nil, false
	}
	var parsed coverageJSON
	if err := json.Unmarshal(data, &parsed); err != nil {
		return 0, nil, false
	}
	var files []standing.FileCoverage
	for _, entry := range parsed.ByFile {
		file, err := standing.NewFileCoverage(entry.FilePath, entry.Covered, entry.Uncovered)
		if err != nil {
			continue
		}
		files = append(files, file)
	}
	return parsed.Percent, files, true
}

func readCoverage(path string) (float64, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(content, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func readLines(path string) ([]string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return nil, true
	}
	return strings.Split(content, "\n"), true
}
