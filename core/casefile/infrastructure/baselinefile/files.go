package baselinefile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/platform/infrastructure/insidefolder"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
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

type scopeJSON struct {
	Pattern  string   `json:"pattern"`
	Excludes []string `json:"excludes,omitempty"`
}

type coverageJSON struct {
	Percent             float64            `json:"percent"`
	CountsUntestedFiles bool               `json:"counts_untested_files"`
	ExcludesTestCode    bool               `json:"excludes_test_code"`
	ByFile              []fileCoverageJSON `json:"by_file"`
	Scope               *scopeJSON         `json:"scope,omitempty"`
}

func scopeJSONOf(coverage standing.Coverage) *scopeJSON {
	scope, known := coverage.Scope()
	if !known {
		return nil
	}
	encoded := &scopeJSON{Pattern: scope.Pattern().String()}
	for _, exclude := range scope.Excludes() {
		encoded.Excludes = append(encoded.Excludes, exclude.String())
	}
	return encoded
}

func (encoded scopeJSON) scope() (projectvo.Scope, error) {
	pattern, err := projectvo.NewTargetPattern(encoded.Pattern)
	if err != nil {
		return projectvo.Scope{}, fmt.Errorf("pattern of the scope: %w", err)
	}
	excludes := make([]projectvo.TargetPattern, 0, len(encoded.Excludes))
	for _, each := range encoded.Excludes {
		exclude, err := projectvo.NewTargetPattern(each)
		if err != nil {
			return projectvo.Scope{}, fmt.Errorf("exclude of the scope: %w", err)
		}
		excludes = append(excludes, exclude)
	}
	scope, err := projectvo.NewScope(pattern, excludes)
	if err != nil {
		return projectvo.Scope{}, fmt.Errorf("scope of the baseline: %w", err)
	}
	return scope, nil
}

func baselineDir(workspace, projectName string) (string, error) {
	dir := filepath.Join(workspace, ".gavel", "baseline", projectName)
	if err := insidefolder.Check(filepath.Join(workspace, ".gavel", "baseline"), dir); err != nil {
		return "", fmt.Errorf("the baseline of %s: %w", projectName, err)
	}
	return dir, nil
}

func readFiles(workspace, projectName string) (standing.Standing, bool, error) {
	dir, err := baselineDir(workspace, projectName)
	if err != nil {
		return standing.Standing{}, false, err
	}
	fingerprints, findingOrigins, hasFindings, err := readEntries(dir, projectName, "findings")
	if err != nil {
		return standing.Standing{}, false, err
	}
	violationIDs, violationOrigins, hasArchitecture, err := readEntries(dir, projectName, "architecture")
	if err != nil {
		return standing.Standing{}, false, err
	}
	stored, hasPercent, err := readCoverageJSON(dir, projectName)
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
		coverage = stored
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

type plannedFile struct {
	name    string
	content []byte
	present bool
}

func writtenFile(name string, content []byte) plannedFile {
	return plannedFile{name: name, content: content, present: true}
}

func absentFile(name string) plannedFile {
	return plannedFile{name: name}
}

func writeFiles(workspace, projectName string, toWrite standing.Standing) error {
	if err := refuseFindingsFilesCannotHold(toWrite); err != nil {
		return err
	}
	planned, err := plannedFilesOf(toWrite)
	if err != nil {
		return err
	}
	dir, err := baselineDir(workspace, projectName)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, dirPermission); err != nil {
		return fmt.Errorf("create baseline directory: %w", err)
	}
	return replaceFiles(dir, planned, os.Rename)
}

func plannedFilesOf(toWrite standing.Standing) ([]plannedFile, error) {
	percent, measured := toWrite.Coverage().Percent()
	byFile, err := coverageByFileOf(percent, measured, toWrite.Coverage())
	if err != nil {
		return nil, err
	}
	return []plannedFile{
		linesOf("findings", entriesOf(toWrite.Fingerprints(), toWrite.Findings().Origins()), toWrite.Findings().IsKnown()),
		linesOf("architecture", entriesOf(toWrite.ViolationIDs(), toWrite.Violations().Origins()), toWrite.Violations().IsKnown()),
		percentOf("coverage", percent, measured),
		byFile,
	}, nil
}

func linesOf(name string, values []string, known bool) plannedFile {
	if !known {
		return absentFile(name)
	}
	if len(values) == 0 {
		return writtenFile(name, nil)
	}
	sorted := make([]string, len(values))
	copy(sorted, values)
	sort.Strings(sorted)
	return writtenFile(name, []byte(strings.Join(sorted, "\n")+"\n"))
}

func percentOf(name string, percent float64, measured bool) plannedFile {
	if !measured {
		return absentFile(name)
	}
	return writtenFile(name, []byte(fmt.Sprintf("%g\n", percent)))
}

func coverageByFileOf(percent float64, measured bool, coverage standing.Coverage) (plannedFile, error) {
	if !measured {
		return absentFile("coverage.json"), nil
	}
	byFile := make([]fileCoverageJSON, 0, len(coverage.Files()))
	for _, file := range coverage.Files() {
		byFile = append(byFile, fileCoverageJSON{FilePath: file.Path(), Covered: file.Covered(), Uncovered: file.Uncovered()})
	}
	data, err := json.Marshal(coverageJSON{Percent: percent, CountsUntestedFiles: true, ExcludesTestCode: true, ByFile: byFile, Scope: scopeJSONOf(coverage)})
	if err != nil {
		return plannedFile{}, fmt.Errorf("encode coverage by file: %w", err)
	}
	return writtenFile("coverage.json", data), nil
}

func staleStagedFiles(dir string, planned []plannedFile) ([]string, error) {
	var stale []string
	for _, file := range planned {
		found, err := filepath.Glob(filepath.Join(dir, "."+file.name+"-*.tmp"))
		if err != nil {
			return nil, fmt.Errorf("look for the files a killed run left for %s: %w", file.name, err)
		}
		stale = append(stale, found...)
	}
	return stale, nil
}

func filesNow(dir string, planned []plannedFile) ([]plannedFile, error) {
	held := make([]plannedFile, 0, len(planned))
	for _, file := range planned {
		path := filepath.Join(dir, file.name)
		if info, err := os.Lstat(path); err == nil && info.IsDir() {
			return nil, fmt.Errorf("replace %s: it is a directory", path)
		}
		content, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			held = append(held, absentFile(file.name))
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("keep %s as it was: %w", path, err)
		}
		held = append(held, writtenFile(file.name, content))
	}
	return held, nil
}

type stagedFiles struct {
	dir         string
	files       []plannedFile
	temporaries map[string]string
}

func stageAll(dir string, files []plannedFile) (stagedFiles, error) {
	staged := stagedFiles{dir: dir, files: files, temporaries: make(map[string]string, len(files))}
	for _, file := range files {
		if !file.present {
			continue
		}
		temporary, err := stageFile(dir, file)
		if err != nil {
			return stagedFiles{}, errors.Join(err, staged.discard())
		}
		staged.temporaries[file.name] = temporary
	}
	return staged, nil
}

func (staged stagedFiles) discard() error {
	return removeAll(slices.Collect(maps.Values(staged.temporaries)))
}

func (staged stagedFiles) put(index int, rename func(from, to string) error) error {
	file := staged.files[index]
	target := filepath.Join(staged.dir, file.name)
	if !file.present {
		return removeIfExists(target)
	}
	if err := rename(staged.temporaries[file.name], target); err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}
	delete(staged.temporaries, file.name)
	return nil
}

func replaceFiles(dir string, planned []plannedFile, rename func(from, to string) error) error {
	stale, err := staleStagedFiles(dir, planned)
	if err != nil {
		return err
	}
	if err := removeAll(stale); err != nil {
		return err
	}
	held, err := filesNow(dir, planned)
	if err != nil {
		return err
	}
	written, err := stageAll(dir, planned)
	if err != nil {
		return err
	}
	kept, err := stageAll(dir, held)
	if err != nil {
		return errors.Join(err, written.discard())
	}
	for index := range planned {
		if err := written.put(index, rename); err != nil {
			return errors.Join(err, kept.putBack(index, rename), written.discard(), kept.discard())
		}
	}
	return kept.discard()
}

func (staged stagedFiles) putBack(replaced int, rename func(from, to string) error) error {
	var failed error
	for index := range replaced {
		if err := staged.put(index, rename); err != nil {
			failed = errors.Join(failed, fmt.Errorf("put it back as it was: %w", err))
		}
	}
	return failed
}

func removeAll(paths []string) error {
	var failed error
	for _, path := range paths {
		if err := removeIfExists(path); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	return failed
}

func stageFile(dir string, file plannedFile) (string, error) {
	temporary, err := os.CreateTemp(dir, "."+file.name+"-*.tmp")
	if err != nil {
		return "", fmt.Errorf("stage %s: %w", filepath.Join(dir, file.name), err)
	}
	name := temporary.Name()
	_, writeErr := temporary.Write(file.content)
	closeErr := temporary.Close()
	failed := errors.Join(writeErr, closeErr)
	if failed == nil {
		failed = os.Chmod(name, filePermission)
	}
	if failed != nil {
		return "", errors.Join(fmt.Errorf("stage %s: %w", filepath.Join(dir, file.name), failed), removeIfExists(name))
	}
	return name, nil
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

func hasRustFile(files []fileCoverageJSON) bool {
	for _, file := range files {
		if strings.HasSuffix(file.FilePath, ".rs") {
			return true
		}
	}
	return false
}

func readCoverageJSON(dir, projectName string) (standing.Coverage, bool, error) {
	const name = "coverage.json"
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return standing.Coverage{}, false, nil
	}
	if err != nil {
		return standing.Coverage{}, false, unreadable(projectName, name, err)
	}
	var parsed coverageJSON
	if err := json.Unmarshal(data, &parsed); err != nil {
		return standing.Coverage{}, false, unreadable(projectName, name, err)
	}
	if !parsed.CountsUntestedFiles || (!parsed.ExcludesTestCode && hasRustFile(parsed.ByFile)) {
		return standing.Coverage{}, false, nil
	}
	files := make([]standing.FileCoverage, 0, len(parsed.ByFile))
	for _, entry := range parsed.ByFile {
		file, err := standing.NewFileCoverage(entry.FilePath, entry.Covered, entry.Uncovered)
		if err != nil {
			return standing.Coverage{}, false, unreadable(projectName, name, fmt.Errorf("file %q: %w", entry.FilePath, err))
		}
		files = append(files, file)
	}
	coverage, err := standing.NewCoverage(parsed.Percent, files)
	if err != nil {
		return standing.Coverage{}, false, unreadable(projectName, name, err)
	}
	if parsed.Scope != nil {
		scope, err := parsed.Scope.scope()
		if err != nil {
			return standing.Coverage{}, false, unreadable(projectName, name, err)
		}
		coverage = coverage.MeasuredOver(scope)
	}
	return coverage, true, nil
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

func BaselinesOfNobody(workspace string, declared []string) ([]string, error) {
	return ofNobodyUnder(filepath.Join(workspace, ".gavel", "baseline"), "", declared)
}

func ofNobodyUnder(dir, prefix string, declared []string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the baselines of the workspace: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := prefix + entry.Name()
		holds := slices.ContainsFunc(declared, func(project string) bool { return strings.HasPrefix(project, name+"/") })
		if !holds && !slices.Contains(declared, name) {
			names = append(names, name)
			continue
		}
		inside, err := ofNobodyUnder(filepath.Join(dir, entry.Name()), name+"/", declared)
		if err != nil {
			return nil, err
		}
		names = append(names, inside...)
	}
	return names, nil
}
