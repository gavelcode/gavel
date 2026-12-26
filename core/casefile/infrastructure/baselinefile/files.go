package baselinefile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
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
	Percent             float64            `json:"percent"`
	CountsUntestedFiles bool               `json:"counts_untested_files"`
	ByFile              []fileCoverageJSON `json:"by_file"`
}

func baselineDir(workspace, projectName string) string {
	return filepath.Join(workspace, ".gavel", "baseline", projectName)
}

func readFiles(workspace, projectName string) (standing.Standing, bool, error) {
	dir := baselineDir(workspace, projectName)
	fingerprints, findingOrigins, hasFindings, err := readEntries(dir, projectName, "findings")
	if err != nil {
		return standing.Standing{}, false, err
	}
	violationIDs, violationOrigins, hasArchitecture, err := readEntries(dir, projectName, "architecture")
	if err != nil {
		return standing.Standing{}, false, err
	}
	percent, files, hasPercent, err := readCoverageJSON(dir, projectName)
	if err != nil {
		return standing.Standing{}, false, err
	}
	if !hasFindings && !hasArchitecture && !hasPercent {
		return standing.Standing{}, false, nil
	}
	violations := standing.UnknownViolations()
	if hasArchitecture {
		violations = standing.KnownViolations(violationIDs).WithOrigins(violationOrigins)
	}
	coverage := standing.Unmeasured()
	if hasPercent {
		measured, err := standing.NewCoverage(percent, files)
		if err != nil {
			return standing.Standing{}, false, unreadable(projectName, "coverage.json", err)
		}
		coverage = measured
	}
	findings := standing.UnknownFindings()
	if hasFindings {
		filed, err := standing.KnownFindings(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: fingerprints})
		if err != nil {
			return standing.Standing{}, false, unreadable(projectName, "findings", err)
		}
		findings = filed.WithOrigins(findingOrigins)
	}
	return standing.New(findings, violations, coverage), true, nil
}

func unreadable(projectName, name string, cause error) error {
	return fmt.Errorf("%w: .gavel/baseline/%s/%s: %w; fix it or restore it from git", baseline.ErrBaselineUnreadable, projectName, name, cause)
}

func refuseFindingsFilesCannotHold(toWrite standing.Standing) error {
	for subtype, fingerprints := range toWrite.Findings().BySubtype() {
		if subtype != evidence.SubtypeCodeQuality && len(fingerprints) > 0 {
			return fmt.Errorf("%w: the findings file holds %s findings only, the baseline has %d of %s", baseline.ErrInvalidBaseline, evidence.SubtypeCodeQuality, len(fingerprints), subtype)
		}
	}
	return nil
}

func writeFiles(workspace, projectName string, toWrite standing.Standing) error {
	if err := refuseFindingsFilesCannotHold(toWrite); err != nil {
		return err
	}
	dir := baselineDir(workspace, projectName)
	if err := os.MkdirAll(dir, dirPermission); err != nil {
		return fmt.Errorf("create baseline directory: %w", err)
	}
	if err := writeKnownLines(filepath.Join(dir, "findings"), entriesOf(toWrite.Fingerprints(), toWrite.Findings().Origins()), toWrite.Findings().IsKnown()); err != nil {
		return fmt.Errorf("write findings: %w", err)
	}
	if err := writeKnownLines(filepath.Join(dir, "architecture"), entriesOf(toWrite.ViolationIDs(), toWrite.Violations().Origins()), toWrite.Violations().IsKnown()); err != nil {
		return fmt.Errorf("write architecture: %w", err)
	}
	percent, measured := toWrite.Coverage().Percent()
	if err := writeOrClearCoverage(filepath.Join(dir, "coverage"), percent, measured); err != nil {
		return fmt.Errorf("write coverage: %w", err)
	}
	if err := writeOrClearFileCoverage(filepath.Join(dir, "coverage.json"), percent, measured, toWrite.Coverage().Files()); err != nil {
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

func writeOrClearFileCoverage(path string, percent float64, measured bool, files []standing.FileCoverage) error {
	if !measured {
		return removeIfExists(path)
	}
	byFile := make([]fileCoverageJSON, 0, len(files))
	for _, file := range files {
		byFile = append(byFile, fileCoverageJSON{FilePath: file.Path(), Covered: file.Covered(), Uncovered: file.Uncovered()})
	}
	data, err := json.Marshal(coverageJSON{Percent: percent, CountsUntestedFiles: true, ByFile: byFile})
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

func readCoverageJSON(dir, projectName string) (float64, []standing.FileCoverage, bool, error) {
	const name = "coverage.json"
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil, false, nil
	}
	if err != nil {
		return 0, nil, false, unreadable(projectName, name, err)
	}
	var parsed coverageJSON
	if err := json.Unmarshal(data, &parsed); err != nil {
		return 0, nil, false, unreadable(projectName, name, err)
	}
	if !parsed.CountsUntestedFiles {
		return 0, nil, false, nil
	}
	files := make([]standing.FileCoverage, 0, len(parsed.ByFile))
	for _, entry := range parsed.ByFile {
		file, err := standing.NewFileCoverage(entry.FilePath, entry.Covered, entry.Uncovered)
		if err != nil {
			return 0, nil, false, unreadable(projectName, name, fmt.Errorf("file %q: %w", entry.FilePath, err))
		}
		files = append(files, file)
	}
	return parsed.Percent, files, true, nil
}

const (
	fieldSeparator   = "\t"
	fieldsWithOrigin = 3
)

func entriesOf(ids []string, origins map[string]standing.Origin) []string {
	ordered := make([]string, len(ids))
	copy(ordered, ids)
	sort.Strings(ordered)
	lines := make([]string, 0, len(ordered))
	for _, entry := range ordered {
		origin, known := origins[entry]
		if !known || origin.IsUnknown() {
			lines = append(lines, quoteField(entry))
			continue
		}
		source, _ := origin.Source()
		place, _ := origin.Place()
		lines = append(lines, strings.Join([]string{quoteField(entry), quoteField(source.String()), quoteField(place)}, fieldSeparator))
	}
	return lines
}

func readEntries(dir, projectName, name string) ([]string, map[string]standing.Origin, bool, error) {
	lines, exists, err := readLines(dir, projectName, name)
	if err != nil || !exists {
		return nil, nil, exists, err
	}
	ids := make([]string, 0, len(lines))
	origins := make(map[string]standing.Origin)
	for number, line := range lines {
		fields := strings.Split(line, fieldSeparator)
		switch len(fields) {
		case 1, fieldsWithOrigin:
			unquoted := make([]string, len(fields))
			for index, field := range fields {
				text, err := unquoteField(field)
				if err != nil {
					return nil, nil, false, unreadable(projectName, name, fmt.Errorf("line %d: %w", number+1, err))
				}
				unquoted[index] = text
			}
			ids = append(ids, unquoted[0])
			if len(unquoted) == 1 {
				continue
			}
			origin, err := originRead(unquoted[1], unquoted[2])
			if err != nil {
				return nil, nil, false, unreadable(projectName, name, fmt.Errorf("line %d: %w", number+1, err))
			}
			if !origin.IsUnknown() {
				origins[unquoted[0]] = origin
			}
		default:
			return nil, nil, false, unreadable(projectName, name, fmt.Errorf("line %d has %d fields, expected 1 or 3", number+1, len(fields)))
		}
	}
	return ids, origins, true, nil
}

func needsQuotes(field string) bool {
	if field == "" {
		return false
	}
	if strings.HasPrefix(field, `"`) || isConflictMarker(field) {
		return true
	}
	if strings.TrimSpace(field) != field {
		return true
	}
	return strings.IndexFunc(field, unicode.IsControl) >= 0
}

func quoteField(field string) string {
	if needsQuotes(field) {
		return strconv.Quote(field)
	}
	return field
}

func unquoteField(field string) (string, error) {
	if !strings.HasPrefix(field, `"`) {
		return field, nil
	}
	text, err := strconv.Unquote(field)
	if err != nil {
		return "", fmt.Errorf("quoted field %s: %w", field, err)
	}
	return text, nil
}

func originRead(source, place string) (standing.Origin, error) {
	if source == "" {
		return standing.NewOrigin(evidence.Source{}, place), nil
	}
	named, err := evidence.NewSource(source)
	if err != nil {
		return standing.Origin{}, fmt.Errorf("source: %w", err)
	}
	return standing.NewOrigin(named, place), nil
}

func readLines(dir, projectName, name string) ([]string, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, unreadable(projectName, name, err)
	}
	lines := make([]string, 0)
	for number, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if isConflictMarker(line) {
			return nil, false, unreadable(projectName, name, fmt.Errorf("line %d is a merge conflict marker", number+1))
		}
		lines = append(lines, line)
	}
	return lines, true, nil
}

func isConflictMarker(line string) bool {
	return line == "=======" ||
		strings.HasPrefix(line, "<<<<<<< ") ||
		strings.HasPrefix(line, ">>>>>>> ") ||
		strings.HasPrefix(line, "||||||| ")
}
