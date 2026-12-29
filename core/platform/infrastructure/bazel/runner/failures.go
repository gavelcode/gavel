package runner

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
)

const (
	errorLinesPerTarget = 2
	targetsNamed        = 3
)

var failedTestStatuses = []string{"FAILED", "TIMEOUT", "INCOMPLETE", "REMOTE_FAILURE"}

type FailedTarget struct {
	Label  string
	Errors []string
}

type BuildFailedError struct {
	Targets  []FailedTarget
	Problems []string
	Cause    error
}

func (e BuildFailedError) Error() string {
	if len(e.Targets) == 0 && len(e.Problems) == 0 {
		return fmt.Sprintf("the bazel build had failures: %v", e.Cause)
	}
	named := append(slices.Clone(e.Problems), describeTargets(e.Targets)...)
	shown := named[:min(len(named), targetsNamed)]
	if hidden := len(named) - len(shown); hidden > 0 {
		shown = append(shown, fmt.Sprintf("and %d more", hidden))
	}
	return "the build failed: " + strings.Join(shown, "; ")
}

func describeTargets(targets []FailedTarget) []string {
	described := make([]string, 0, len(targets))
	for _, target := range targets {
		described = append(described, target.describe())
	}
	return described
}

func (e BuildFailedError) Unwrap() error { return e.Cause }

func (t FailedTarget) describe() string {
	if len(t.Errors) == 0 {
		return t.Label
	}
	shown := t.Errors[:min(len(t.Errors), errorLinesPerTarget)]
	label := t.Label
	if label == "" {
		return strings.Join(shown, " ")
	}
	return label + ": " + strings.Join(shown, " ")
}

type buildFailures struct {
	targets  []FailedTarget
	problems []string
	tests    []string
}

var fileProblem = regexp.MustCompile(`^ERROR: (\S+:\d+:\d+: .+)$`)

func readBuildFailures(bepPath string) (buildFailures, error) {
	data, err := os.ReadFile(bepPath)
	if err != nil {
		return buildFailures{}, fmt.Errorf("read build event stream: %w", err)
	}
	var found buildFailures
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, initialBuildEventBuffer), maxBuildEventBytes)
	for scanner.Scan() {
		var event bepEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return buildFailures{}, fmt.Errorf("decode build event: %w", err)
		}
		switch {
		case event.Action != nil && event.Action.ExitCode != 0 && event.ID.ActionCompleted != nil:
			found.add(event.ID.ActionCompleted.Label, stderrLines(event.Action.Stderr))
		case event.Aborted != nil:
			found.add(labelOfAborted(event), splitLines(event.Aborted.Description))
		case event.Progress != nil:
			found.addProblems(event.Progress.Stderr)
		case event.TestSummary != nil && event.ID.TestSummary != nil && slices.Contains(failedTestStatuses, event.TestSummary.OverallStatus):
			found.tests = append(found.tests, event.ID.TestSummary.Label)
		}
	}
	if err := scanner.Err(); err != nil {
		return buildFailures{}, fmt.Errorf("read build event stream: %w", err)
	}
	found.targets = slices.DeleteFunc(found.targets, func(target FailedTarget) bool {
		return len(target.Errors) == 0 && (target.Label == "" || len(found.problems) > 0)
	})
	slices.SortFunc(found.targets, func(a, b FailedTarget) int { return strings.Compare(a.Label, b.Label) })
	slices.Sort(found.tests)
	found.tests = slices.Compact(found.tests)
	return found, nil
}

func (f *buildFailures) addProblems(stderr string) {
	for _, line := range strings.Split(stderr, "\n") {
		match := fileProblem.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil || strings.Contains(match[1], " failed: (Exit ") || strings.Contains(match[1], ": no such target ") {
			continue
		}
		if !slices.Contains(f.problems, match[1]) {
			f.problems = append(f.problems, match[1])
		}
	}
}

func (f *buildFailures) add(label string, lines []string) {
	position := slices.IndexFunc(f.targets, func(known FailedTarget) bool { return known.Label == label })
	if position < 0 {
		f.targets = append(f.targets, FailedTarget{Label: label, Errors: lines})
		return
	}
	for _, line := range lines {
		if !slices.Contains(f.targets[position].Errors, line) {
			f.targets[position].Errors = append(f.targets[position].Errors, line)
		}
	}
}

func labelOfAborted(event bepEvent) string {
	switch {
	case event.ID.UnconfiguredLabel != nil:
		return event.ID.UnconfiguredLabel.Label
	case event.ID.ConfiguredLabel != nil:
		return event.ID.ConfiguredLabel.Label
	case event.ID.TargetCompleted != nil:
		return event.ID.TargetCompleted.Label
	}
	return ""
}

func stderrLines(file *bepFile) []string {
	if file == nil {
		return nil
	}
	parsed, err := url.Parse(file.URI)
	if err != nil || parsed.Scheme != "file" {
		return nil
	}
	data, err := os.ReadFile(parsed.Path)
	if err != nil {
		return nil
	}
	return splitLines(string(data))
}

func splitLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return lines
}
