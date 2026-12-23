package runner

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	maxBuildEventBytes      = 64 << 20
	initialBuildEventBuffer = 1 << 20
	submissionsOutputGroup  = "gavel_submissions"
)

func newBuildEventFile(prefix string) (string, func(), error) {
	workDir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", nil, fmt.Errorf("create scratch dir: %w", err)
	}
	return filepath.Join(workDir, "bep.json"), func() { _ = os.RemoveAll(workDir) }, nil
}

type reportedFile struct {
	name string
	path string
}

type bepFile struct {
	Name       string   `json:"name"`
	URI        string   `json:"uri"`
	PathPrefix []string `json:"pathPrefix"`
}

type bepEvent struct {
	ID struct {
		NamedSet struct {
			ID string `json:"id"`
		} `json:"namedSet"`
		TargetCompleted *struct {
			Aspect string `json:"aspect"`
		} `json:"targetCompleted"`
		TestResult *struct {
			Label string `json:"label"`
		} `json:"testResult"`
	} `json:"id"`
	NamedSetOfFiles *struct {
		Files    []bepFile `json:"files"`
		FileSets []struct {
			ID string `json:"id"`
		} `json:"fileSets"`
	} `json:"namedSetOfFiles"`
	WorkspaceInfo *struct {
		LocalExecRoot string `json:"localExecRoot"`
	} `json:"workspaceInfo"`
	TestResult *struct {
		TestActionOutput []bepFile `json:"testActionOutput"`
	} `json:"testResult"`
	Completed *struct {
		OutputGroup []struct {
			Name     string `json:"name"`
			FileSets []struct {
				ID string `json:"id"`
			} `json:"fileSets"`
		} `json:"outputGroup"`
	} `json:"completed"`
}

func submissionFiles(bepPath string) ([]reportedFile, error) {
	data, err := os.ReadFile(bepPath)
	if err != nil {
		return nil, fmt.Errorf("read build event stream: %w", err)
	}
	sets := make(map[string]*bepEvent)
	var roots []string
	var execRoot string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, initialBuildEventBuffer), maxBuildEventBytes)
	for scanner.Scan() {
		var event bepEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return nil, fmt.Errorf("decode build event: %w", err)
		}
		switch {
		case event.WorkspaceInfo != nil:
			execRoot = event.WorkspaceInfo.LocalExecRoot
		case event.NamedSetOfFiles != nil:
			sets[event.ID.NamedSet.ID] = &event
		case event.ID.TargetCompleted != nil && event.ID.TargetCompleted.Aspect != "" && event.Completed != nil:
			for _, group := range event.Completed.OutputGroup {
				if group.Name != submissionsOutputGroup {
					continue
				}
				for _, set := range group.FileSets {
					roots = append(roots, set.ID)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read build event stream: %w", err)
	}

	var pending []bepFile
	seenSets := make(map[string]bool)
	var visit func(setID string) error
	visit = func(setID string) error {
		if seenSets[setID] {
			return nil
		}
		seenSets[setID] = true
		set, ok := sets[setID]
		if !ok {
			return fmt.Errorf("build event stream references unknown file set %q", setID)
		}
		pending = append(pending, set.NamedSetOfFiles.Files...)
		for _, child := range set.NamedSetOfFiles.FileSets {
			if err := visit(child.ID); err != nil {
				return err
			}
		}
		return nil
	}
	for _, root := range roots {
		if err := visit(root); err != nil {
			return nil, err
		}
	}

	var files []reportedFile
	seenFiles := make(map[string]bool)
	for _, file := range pending {
		path, err := resolvePath(execRoot, file)
		if err != nil {
			return nil, err
		}
		if !seenFiles[path] {
			seenFiles[path] = true
			files = append(files, reportedFile{name: file.Name, path: path})
		}
	}
	slices.SortFunc(files, func(a, b reportedFile) int { return strings.Compare(a.name, b.name) })
	return files, nil
}

func resolvePath(execRoot string, file bepFile) (string, error) {
	if execRoot != "" && len(file.PathPrefix) > 0 {
		return filepath.Join(append(append([]string{execRoot}, file.PathPrefix...), file.Name)...), nil
	}
	return localPath(file.URI)
}

func localPath(uri string) (string, error) {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "file" {
		return "", fmt.Errorf("build reported an output that is not a local file: %q", uri)
	}
	return parsed.Path, nil
}

type reportedTest struct {
	label string
	uri   string
}

func reportedTestCoverage(bepPath string) ([]reportedTest, error) {
	data, err := os.ReadFile(bepPath)
	if err != nil {
		return nil, fmt.Errorf("read build event stream: %w", err)
	}
	byLabel := make(map[string]string)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, initialBuildEventBuffer), maxBuildEventBytes)
	for scanner.Scan() {
		var event bepEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return nil, fmt.Errorf("read build event stream: decode event: %w", err)
		}
		if event.TestResult == nil || event.ID.TestResult == nil {
			continue
		}
		for _, output := range event.TestResult.TestActionOutput {
			if output.Name == "test.lcov" {
				byLabel[event.ID.TestResult.Label] = output.URI
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read build event stream: %w", err)
	}
	tests := make([]reportedTest, 0, len(byLabel))
	for label, uri := range byLabel {
		tests = append(tests, reportedTest{label: label, uri: uri})
	}
	slices.SortFunc(tests, func(a, b reportedTest) int { return strings.Compare(a.label, b.label) })
	return tests, nil
}
