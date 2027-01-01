package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	checkTarget = "//:gavel_lint_config"
	checkLimit  = 5 * time.Minute
	outputTail  = 3
	lockFile    = "MODULE.bazel.lock"
	lockMode    = 0o644
)

var (
	undefinedConfig   = regexp.MustCompile(`^Config value '([^']+)' is not defined in any \.rc file$`)
	fatalLine         = regexp.MustCompile(`^\[FATAL [^\]]*\] (.+)$`)
	datedLine         = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} (.+)$`)
	informingLine     = regexp.MustCompile(`^(INFO|WARNING|DEBUG|\[INFO|\[WARNING|Loading|Analyzing|Computing)\b`)
	repeatsAnother    = regexp.MustCompile(`^Error computing the main repository mapping: error parsing \S+ file for <root>$`)
	closingLine       = regexp.MustCompile(`^(Build did NOT complete successfully|Couldn't start the build)`)
	skippedDownloadOf = regexp.MustCompile(`^(Downloading|Skipping basic authentication) `)
)

func checkArgs(configs []string) []string {
	args := verbWithConfigs("build", configs)
	return append(args, "--nobuild", "--noshow_progress", "--", checkTarget)
}

func (b *Bazel) CheckFiles(ctx context.Context, workspace string, configs []string, namedIn string) (problems []string, err error) {
	ctx, cancel := context.WithTimeout(ctx, checkLimit)
	defer cancel()

	putLockBack := keepLock(filepath.Join(workspace, lockFile))
	defer func() {
		if restoreErr := putLockBack(); restoreErr != nil && err == nil {
			err = fmt.Errorf("leave the workspace as it was: %w", restoreErr)
		}
	}()

	remaining := append([]string(nil), configs...)
	for {
		stdout, stderr, runErr := b.runner.Run(ctx, workspace, "bazel", checkArgs(remaining)...)
		if runErr == nil {
			return problems, nil
		}
		switch {
		case errors.Is(runErr, exec.ErrNotFound):
			return nil, errors.New("bazel was not found in the PATH: install Bazel (or Bazelisk) and try again")
		case ctx.Err() != nil:
			return nil, fmt.Errorf("bazel did not end within %s", checkLimit)
		}
		found := problemsIn(string(stdout)+"\n"+string(stderr), workspace, runErr)
		dropped := false
		for _, problem := range found {
			match := undefinedConfig.FindStringSubmatch(problem)
			if match != nil && slices.Contains(remaining, match[1]) {
				dropped = true
				problems = append(problems, problem+" (bazel_config of "+namedIn+")")
				remaining = withoutConfig(remaining, match[1])
				continue
			}
			problems = append(problems, problem)
		}
		if !dropped {
			return problems, nil
		}
	}
}

func keepLock(lock string) (putBack func() error) {
	kept, err := os.ReadFile(lock)
	switch {
	case err == nil:
		return func() error { return rewrite(lock, kept) }
	case errors.Is(err, fs.ErrNotExist):
		return func() error { return removeIfThere(lock) }
	}
	return func() error { return nil }
}

func rewrite(lock string, kept []byte) error {
	if current, err := os.ReadFile(lock); err == nil && bytes.Equal(current, kept) {
		return nil
	}
	if err := os.WriteFile(lock, kept, lockMode); err != nil {
		return fmt.Errorf("restore %s: %w", lockFile, err)
	}
	return nil
}

func removeIfThere(lock string) error {
	if err := os.Remove(lock); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", lockFile, err)
	}
	return nil
}

func withoutConfig(configs []string, name string) []string {
	kept := make([]string, 0, len(configs))
	for _, config := range configs {
		if config != name {
			kept = append(kept, config)
		}
	}
	return kept
}

func problemsIn(output, workspace string, runErr error) []string {
	var problems []string
	var current *string
	listing := false
	flush := func() {
		if current != nil && !repeatsAnother.MatchString(*current) && !closingLine.MatchString(*current) {
			problems = append(problems, readable(*current, workspace))
		}
		current = nil
		listing = false
	}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "ERROR: "):
			flush()
			text := strings.TrimPrefix(line, "ERROR: ")
			current = &text
		case fatalLine.MatchString(line):
			flush()
			text := fatalLine.FindStringSubmatch(line)[1]
			current = &text
		case datedLine.MatchString(line):
			flush()
			text := datedLine.FindStringSubmatch(line)[1]
			if !skippedDownloadOf.MatchString(text) {
				current = &text
			}
		case informingLine.MatchString(line):
			flush()
		case current != nil && line != "-":
			joined := *current + " " + line
			if item, found := strings.CutPrefix(line, "* "); found {
				joined = *current + " " + item
				if listing {
					joined = *current + "; " + item
				}
				listing = true
			}
			current = &joined
		}
	}
	flush()
	if len(problems) == 0 {
		return []string{unexplained(output, runErr)}
	}
	return problems
}

func readable(problem, workspace string) string {
	text := strings.ReplaceAll(problem, workspace+"/", "")
	text = strings.ReplaceAll(text, "<root>", "MODULE.bazel")
	text = strings.ReplaceAll(text, " (are you in your source checkout/WORKSPACE?)", "")
	text = strings.TrimPrefix(text, "Error computing the main repository mapping: ")
	if strings.Contains(text, "could not download Bazel") {
		text += " (the version is set in .bazelversion)"
	}
	return strings.Join(strings.Fields(text), " ")
}

func unexplained(output string, runErr error) string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) > outputTail {
		lines = lines[len(lines)-outputTail:]
	}
	code := -1
	var exit interface{ ExitCode() int }
	if errors.As(runErr, &exit) {
		code = exit.ExitCode()
	}
	return fmt.Sprintf("bazel stopped with exit code %d: %s", code, strings.Join(lines, " "))
}
