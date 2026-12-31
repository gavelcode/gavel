package verdictfile

import (
	"context"
	encjson "encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	verdictvo "github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/platform/infrastructure/insidefolder"
)

const (
	dirPermission  = 0o755
	filePermission = 0o644

	gavelDir    = ".gavel"
	resultsDir  = "results"
	verdictFile = "verdict.json"

	markFile            = "unfinished"
	notKnownFullFile    = ".unfinished-not-known-full"
	notKnownPartialFile = ".unfinished-not-known-partial"
)

type Store struct{}

type findingFile struct {
	Tool        string `json:"tool"`
	RuleID      string `json:"rule_id"`
	Severity    string `json:"severity"`
	FilePath    string `json:"file_path"`
	Line        int    `json:"line"`
	Message     string `json:"message"`
	Fingerprint string `json:"fingerprint"`
	Status      string `json:"status,omitempty"`
	Provenance  string `json:"provenance"`
}

type violationFile struct {
	Rule      string `json:"rule"`
	SourcePkg string `json:"source_pkg"`
	TargetPkg string `json:"target_pkg"`
	Message   string `json:"message"`
	Status    string `json:"status,omitempty"`
}

type deltaFile struct {
	HasPrevious     bool   `json:"has_previous"`
	NewCount        int    `json:"new_count"`
	FixedCount      int    `json:"fixed_count"`
	WhyFixedUnknown string `json:"fixed_unknown_because,omitempty"`
	ExistingCount   int    `json:"existing_count"`
}

type toolFailureFile struct {
	Tool     string `json:"tool"`
	Reason   string `json:"reason"`
	Degraded bool   `json:"degraded,omitempty"`
}

type noteFile struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

type verdictContent struct {
	Name               string            `json:"name"`
	Verdict            string            `json:"verdict"`
	CommitSHA          string            `json:"commit_sha,omitempty"`
	Branch             string            `json:"branch,omitempty"`
	StartedAt          string            `json:"started_at,omitempty"`
	CoveragePercent    *float64          `json:"coverage_percent,omitempty"`
	Findings           []findingFile     `json:"findings"`
	Violations         []violationFile   `json:"violations,omitempty"`
	Delta              *deltaFile        `json:"delta,omitempty"`
	Absolute           bool              `json:"absolute,omitempty"`
	Compared           bool              `json:"compared,omitempty"`
	ToolFailures       []toolFailureFile `json:"tool_failures,omitempty"`
	AnalysisIncomplete bool              `json:"analysis_incomplete,omitempty"`
	Notes              []noteFile        `json:"notes,omitempty"`
	UncommittedChanges []string          `json:"uncommitted_changes,omitempty"`
}

func (Store) Save(_ context.Context, workspace string, verdicts []storedverdicts.Verdict) error {
	for _, verdict := range verdicts {
		if err := save(workspace, verdict); err != nil {
			return fmt.Errorf("cache %s: %w", verdict.Name, err)
		}
	}
	return nil
}

func (Store) Forget(_ context.Context, workspace string, projects []string) error {
	for _, project := range projects {
		if err := insidefolder.Check(filepath.Join(workspace, gavelDir, resultsDir), filepath.Join(workspace, gavelDir, resultsDir, project)); err != nil {
			return fmt.Errorf("forget the stored verdict of %s: %w", project, err)
		}
		path := filepath.Join(workspace, gavelDir, resultsDir, project, verdictFile)
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return fmt.Errorf("forget the stored verdict of %s: %w", project, err)
		}
	}
	return nil
}

func (Store) Leave(_ context.Context, workspace string, runs []storedverdicts.Unfinished) error {
	for _, run := range runs {
		path, err := markPath(workspace, run)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), dirPermission); err != nil {
			return fmt.Errorf("mark %s as not finished: %w", describe(run), err)
		}
		stamp := run.StartedAt.UTC().Format(time.RFC3339)
		if err := os.WriteFile(path, []byte(stamp+"\n"), filePermission); err != nil {
			return fmt.Errorf("mark %s as not finished: %w", describe(run), err)
		}
	}
	return nil
}

func (Store) Finish(_ context.Context, workspace string, runs []storedverdicts.Unfinished) error {
	for _, run := range runs {
		path, err := markPath(workspace, run)
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return fmt.Errorf("take away the mark of %s: %w", describe(run), err)
		}
	}
	return nil
}

func (Store) Unfinished(_ context.Context, workspace string) ([]storedverdicts.Unfinished, error) {
	root := filepath.Join(workspace, gavelDir, resultsDir)
	var found []storedverdicts.Unfinished
	walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, fs.ErrNotExist) && path == root {
				return filepath.SkipAll
			}
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		run, marked := markAt(root, path, entry.Name())
		if !marked {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read the mark %s: %w", path, err)
		}
		if started, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data))); err == nil {
			run.StartedAt = started
		}
		found = append(found, run)
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("look for runs that did not finish: %w", walkErr)
	}
	return found, nil
}

func markAt(root, path, name string) (storedverdicts.Unfinished, bool) {
	switch {
	case filepath.Dir(path) == root && name == notKnownFullFile:
		return storedverdicts.Unfinished{Full: true}, true
	case filepath.Dir(path) == root && name == notKnownPartialFile:
		return storedverdicts.Unfinished{}, true
	case name == markFile && filepath.Dir(path) != root:
		return storedverdicts.Unfinished{Project: projectOf(root, path)}, true
	}
	return storedverdicts.Unfinished{}, false
}

func markPath(workspace string, run storedverdicts.Unfinished) (string, error) {
	root := filepath.Join(workspace, gavelDir, resultsDir)
	switch {
	case run.NotKnown() && run.Full:
		return filepath.Join(root, notKnownFullFile), nil
	case run.NotKnown():
		return filepath.Join(root, notKnownPartialFile), nil
	}
	folder := filepath.Join(root, run.Project)
	if err := insidefolder.Check(root, folder); err != nil {
		return "", fmt.Errorf("mark %s as not finished: %w", describe(run), err)
	}
	return filepath.Join(folder, markFile), nil
}

func describe(run storedverdicts.Unfinished) string {
	if run.NotKnown() {
		return "a run that did not know its projects"
	}
	return run.Project
}

func save(workspace string, verdict storedverdicts.Verdict) error {
	dir := filepath.Join(workspace, gavelDir, resultsDir, verdict.Name)
	if err := insidefolder.Check(filepath.Join(workspace, gavelDir, resultsDir), dir); err != nil {
		return fmt.Errorf("the stored verdict: %w", err)
	}
	if err := os.MkdirAll(dir, dirPermission); err != nil {
		return fmt.Errorf("create results dir: %w", err)
	}
	data, err := encjson.MarshalIndent(contentOf(verdict), "", "  ")
	if err != nil {
		return fmt.Errorf("marshal verdict: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, verdictFile), data, filePermission); err != nil {
		return fmt.Errorf("write verdict: %w", err)
	}
	return nil
}

func contentOf(verdict storedverdicts.Verdict) verdictContent {
	content := verdictContent{
		Name:               verdict.Name,
		Verdict:            verdict.Outcome,
		CommitSHA:          verdict.CommitSHA,
		Branch:             verdict.Branch,
		CoveragePercent:    verdict.CoveragePercent,
		Absolute:           verdict.Absolute,
		Compared:           verdict.Compared,
		AnalysisIncomplete: verdict.AnalysisIncomplete,
		UncommittedChanges: verdict.UncommittedChanges,
		Findings:           make([]findingFile, 0, len(verdict.Findings)),
	}
	for _, failed := range verdict.ToolFailures {
		content.ToolFailures = append(content.ToolFailures, toolFailureFile(failed))
	}
	for _, note := range verdict.Notes {
		content.Notes = append(content.Notes, noteFile(note))
	}
	if !verdict.StartedAt.IsZero() {
		content.StartedAt = verdict.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	for _, finding := range verdict.Findings {
		content.Findings = append(content.Findings, findingFile(finding))
	}
	for _, violation := range verdict.Violations {
		content.Violations = append(content.Violations, violationFile(violation))
	}
	if verdict.Delta != nil {
		delta := deltaFile(*verdict.Delta)
		content.Delta = &delta
	}
	return content
}

func (Store) Load(_ context.Context, workspace string) (storedverdicts.Loaded, error) {
	dir := filepath.Join(workspace, gavelDir, resultsDir)
	if _, err := os.ReadDir(dir); err != nil {
		if os.IsNotExist(err) {
			return storedverdicts.Loaded{}, storedverdicts.ErrNoResults
		}
		return storedverdicts.Loaded{}, fmt.Errorf("read results dir: %w", err)
	}

	var verdictPaths []string
	walkErr := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("read %s: %w", path, walkErr)
		}
		if entry.Name() == verdictFile {
			verdictPaths = append(verdictPaths, path)
		}
		return nil
	})
	if walkErr != nil {
		return storedverdicts.Loaded{}, fmt.Errorf("walk the results of %s: %w", dir, walkErr)
	}

	var loaded storedverdicts.Loaded
	for _, path := range verdictPaths {
		data, err := os.ReadFile(path)
		if err != nil {
			return storedverdicts.Loaded{}, fmt.Errorf("read %s: %w", path, err)
		}
		var content verdictContent
		if err := encjson.Unmarshal(data, &content); err != nil {
			loaded.Unreadable = append(loaded.Unreadable, storedverdicts.Unreadable{Project: projectOf(dir, path), Location: path})
			continue
		}
		verdict, err := verdictOf(content)
		if err != nil {
			loaded.Unreadable = append(loaded.Unreadable, storedverdicts.Unreadable{Project: projectOf(dir, path), Location: path})
			continue
		}
		loaded.Verdicts = append(loaded.Verdicts, verdict)
	}
	if len(loaded.Verdicts) == 0 {
		return loaded, storedverdicts.ErrNoResults
	}
	return loaded, nil
}

func projectOf(results, verdictPath string) string {
	name, err := filepath.Rel(results, filepath.Dir(verdictPath))
	if err != nil {
		return filepath.ToSlash(filepath.Dir(verdictPath))
	}
	return filepath.ToSlash(name)
}

var errNotAVerdict = errors.New("the file is not a verdict")

func verdictOf(content verdictContent) (storedverdicts.Verdict, error) {
	if strings.TrimSpace(content.Name) == "" {
		return storedverdicts.Verdict{}, fmt.Errorf("%w: it names no project", errNotAVerdict)
	}
	if _, err := verdictvo.NewOutcome(content.Verdict); err != nil {
		return storedverdicts.Verdict{}, fmt.Errorf("read the outcome of %s: %w", content.Name, err)
	}
	stored := storedverdicts.Verdict{
		Name:               content.Name,
		Outcome:            content.Verdict,
		CommitSHA:          content.CommitSHA,
		Branch:             content.Branch,
		CoveragePercent:    content.CoveragePercent,
		Absolute:           content.Absolute,
		Compared:           content.Compared,
		AnalysisIncomplete: content.AnalysisIncomplete,
		UncommittedChanges: content.UncommittedChanges,
	}
	for _, failed := range content.ToolFailures {
		stored.ToolFailures = append(stored.ToolFailures, storedverdicts.ToolFailure(failed))
	}
	for _, note := range content.Notes {
		stored.Notes = append(stored.Notes, storedverdicts.Note(note))
	}
	if content.StartedAt != "" {
		startedAt, err := time.Parse(time.RFC3339, content.StartedAt)
		if err != nil {
			return storedverdicts.Verdict{}, fmt.Errorf("started_at of %s: %w", content.Name, err)
		}
		stored.StartedAt = startedAt
	}
	for _, finding := range content.Findings {
		stored.Findings = append(stored.Findings, storedverdicts.Finding(finding))
	}
	for _, violation := range content.Violations {
		stored.Violations = append(stored.Violations, storedverdicts.Violation(violation))
	}
	if content.Delta != nil {
		delta := storedverdicts.Delta(*content.Delta)
		stored.Delta = &delta
	}
	return stored, nil
}
