package runner

import (
	"bufio"
	"bytes"
	"cmp"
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

func newBuildEventFile(prefix string) (string, func() error, error) {
	workDir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", nil, fmt.Errorf("create scratch dir: %w", err)
	}
	remove := func() error {
		if err := os.RemoveAll(workDir); err != nil {
			return fmt.Errorf("remove scratch dir %s: %w", workDir, err)
		}
		return nil
	}
	return filepath.Join(workDir, "bep.json"), remove, nil
}

type reportedFile struct {
	name    string
	path    string
	aspects []string
}

type submissionRoot struct {
	setID  string
	aspect string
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
			Label  string `json:"label"`
		} `json:"targetCompleted"`
		ActionCompleted *struct {
			Label string `json:"label"`
		} `json:"actionCompleted"`
		UnconfiguredLabel *struct {
			Label string `json:"label"`
		} `json:"unconfiguredLabel"`
		ConfiguredLabel *struct {
			Label string `json:"label"`
		} `json:"configuredLabel"`
		TestSummary *struct {
			Label string `json:"label"`
		} `json:"testSummary"`
		TestResult *struct {
			Label   string `json:"label"`
			Run     int    `json:"run"`
			Shard   int    `json:"shard"`
			Attempt int    `json:"attempt"`
		} `json:"testResult"`
	} `json:"id"`
	NamedSetOfFiles *struct {
		Files    []bepFile `json:"files"`
		FileSets []struct {
			ID string `json:"id"`
		} `json:"fileSets"`
	} `json:"namedSetOfFiles"`
	Action *struct {
		ExitCode int      `json:"exitCode"`
		Stderr   *bepFile `json:"stderr"`
	} `json:"action"`
	Aborted *struct {
		Description string `json:"description"`
	} `json:"aborted"`
	TestSummary *struct {
		OverallStatus string `json:"overallStatus"`
	} `json:"testSummary"`
	Progress *struct {
		Stderr string `json:"stderr"`
	} `json:"progress"`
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
	var roots []submissionRoot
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
					roots = append(roots, submissionRoot{setID: set.ID, aspect: aspectNameOf(event.ID.TargetCompleted.Aspect)})
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read build event stream: %w", err)
	}

	var files []reportedFile
	indexOfPath := make(map[string]int)
	for _, root := range roots {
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
		if err := visit(root.setID); err != nil {
			return nil, err
		}
		for _, file := range pending {
			path, err := resolvePath(execRoot, file)
			if err != nil {
				return nil, err
			}
			index, seen := indexOfPath[path]
			if !seen {
				indexOfPath[path] = len(files)
				files = append(files, reportedFile{name: file.Name, path: path})
				index = len(files) - 1
			}
			if root.aspect != "" && !slices.Contains(files[index].aspects, root.aspect) {
				files[index].aspects = append(files[index].aspects, root.aspect)
			}
		}
	}
	slices.SortFunc(files, func(a, b reportedFile) int { return strings.Compare(a.name, b.name) })
	return files, nil
}

func aspectNameOf(label string) string {
	_, name, found := strings.Cut(label, "%")
	if !found {
		return ""
	}
	name, _, _ = strings.Cut(name, "[")
	return name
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
	label  string
	run    int
	shard  int
	runs   int
	shards int
	uri    string
}

type testSlot struct {
	label string
	run   int
	shard int
}

func reportedTestCoverage(bepPath string) ([]reportedTest, error) {
	data, err := os.ReadFile(bepPath)
	if err != nil {
		return nil, fmt.Errorf("read build event stream: %w", err)
	}
	type attemptOutput struct {
		attempt int
		uri     string
	}
	finalAttempt := make(map[testSlot]attemptOutput)
	runs := make(map[string]int)
	shards := make(map[string]int)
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
		result := event.ID.TestResult
		runs[result.Label] = max(runs[result.Label], result.Run)
		shards[result.Label] = max(shards[result.Label], result.Shard)
		for _, output := range event.TestResult.TestActionOutput {
			if output.Name != "test.lcov" {
				continue
			}
			slot := testSlot{label: result.Label, run: result.Run, shard: result.Shard}
			if known, seen := finalAttempt[slot]; !seen || result.Attempt >= known.attempt {
				finalAttempt[slot] = attemptOutput{attempt: result.Attempt, uri: output.URI}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read build event stream: %w", err)
	}
	tests := make([]reportedTest, 0, len(finalAttempt))
	for slot, output := range finalAttempt {
		tests = append(tests, reportedTest{label: slot.label, run: slot.run, shard: slot.shard, runs: runs[slot.label], shards: shards[slot.label], uri: output.uri})
	}
	slices.SortFunc(tests, func(a, b reportedTest) int {
		return cmp.Or(strings.Compare(a.label, b.label), cmp.Compare(a.run, b.run), cmp.Compare(a.shard, b.shard))
	})
	return tests, nil
}
