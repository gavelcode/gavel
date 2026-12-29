package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	binarySniffBytes = 8000
	readChunkBytes   = 32 * 1024
)

var hunkHeaderRegexp = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func (sc *SourceContext) ChangedLines(ctx context.Context, workspace, baseRef string) (map[string][]int, error) {
	mergeBase, err := resolveMergeBase(ctx, workspace, baseRef)
	if err != nil {
		return nil, err
	}

	diffOut, err := exec.CommandContext(ctx, "git", "-C", workspace,
		"-c", "core.quotePath=false",
		"diff", "--no-ext-diff", "--no-textconv", "--no-color",
		"--src-prefix=a/", "--dst-prefix=b/", "--relative", "--unified=0", "--inter-hunk-context=0", "--find-renames",
		mergeBase).Output()
	if err != nil {
		return nil, commandFailure("diff", err)
	}

	changed, err := parseDiffOutput(string(diffOut))
	if err != nil {
		return nil, err
	}
	if err := addUntrackedFiles(ctx, workspace, changed); err != nil {
		return nil, err
	}
	return changed, nil
}

func addUntrackedFiles(ctx context.Context, workspace string, changed map[string][]int) error {
	listed, err := exec.CommandContext(ctx, "git", "-C", workspace,
		"ls-files", "--others", "--exclude-standard", "-z").Output()
	if err != nil {
		return commandFailure("ls-files", err)
	}
	for _, name := range strings.Split(string(listed), "\x00") {
		if name == "" || strings.HasSuffix(name, "/") {
			continue
		}
		lines, err := linesOfTextFile(filepath.Join(workspace, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		if len(lines) > 0 {
			changed[name] = lines
		}
	}
	return nil
}

func linesOfTextFile(path string) (lines []int, err error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("read untracked file %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open untracked file %s: %w", path, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close untracked file %s: %w", path, closeErr)
		}
	}()

	reader := bufio.NewReader(file)
	head, err := reader.Peek(binarySniffBytes)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, fmt.Errorf("read untracked file %s: %w", path, err)
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return nil, nil
	}
	count := 0
	total := 0
	var last byte
	buffer := make([]byte, readChunkBytes)
	for {
		read, err := reader.Read(buffer)
		count += bytes.Count(buffer[:read], []byte{'\n'})
		if read > 0 {
			total += read
			last = buffer[read-1]
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read untracked file %s: %w", path, err)
		}
	}
	if total > 0 && last != '\n' {
		count++
	}
	lines = make([]int, count)
	for index := range lines {
		lines[index] = index + 1
	}
	return lines, nil
}

func resolveMergeBase(ctx context.Context, workspace, baseRef string) (string, error) {
	candidates := []string{"refs/heads/" + baseRef, "refs/remotes/origin/" + baseRef}
	nearest, nearestDistance := "", -1
	for _, ref := range candidates {
		if _, err := exec.CommandContext(ctx, "git", "-C", workspace, "show-ref", "--verify", "--quiet", ref).Output(); err != nil {
			if exitedWith(err, 1) {
				continue
			}
			return "", commandFailure("show-ref", err)
		}
		out, err := exec.CommandContext(ctx, "git", "-C", workspace, "merge-base", "--end-of-options", ref, "HEAD").Output()
		if err != nil {
			if exitedWith(err, 1) {
				continue
			}
			return "", commandFailure("merge-base", err)
		}
		base := strings.TrimSpace(string(out))
		distance, err := commitsBetween(ctx, workspace, base)
		if err != nil {
			return "", err
		}
		if nearestDistance < 0 || distance < nearestDistance {
			nearest, nearestDistance = base, distance
		}
	}
	if nearest == "" {
		return "", BranchNotFoundError{message: fmt.Sprintf("git merge-base: no common history between HEAD and %q or %q", candidates[0], candidates[1])}
	}
	return nearest, nil
}

func commitsBetween(ctx context.Context, workspace, base string) (int, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", workspace, "rev-list", "--count", base+"..HEAD").Output()
	if err != nil {
		return 0, fmt.Errorf("count the commits since the merge base %s: %w", base, commandFailure("rev-list", err))
	}
	count, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, fmt.Errorf("git rev-list: %q is not a count of commits: %w", strings.TrimSpace(string(out)), err)
	}
	return count, nil
}

func parseDiffOutput(output string) (map[string][]int, error) {
	result := make(map[string][]int)
	var currentFile string
	remaining := 0

	for _, line := range strings.Split(output, "\n") {
		if remaining > 0 && line != "" && line[0] != '\\' {
			remaining--
			continue
		}

		if rest, ok := strings.CutPrefix(line, "+++ "); ok {
			currentFile = diffTargetName(rest)
			continue
		}

		matches := hunkHeaderRegexp.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		oldCount, err := hunkCount(matches[1], line)
		if err != nil {
			return nil, err
		}
		start, err := strconv.Atoi(matches[2])
		if err != nil {
			return nil, fmt.Errorf("parse hunk start in %q: %w", line, err)
		}
		count, err := hunkCount(matches[3], line)
		if err != nil {
			return nil, err
		}
		remaining = oldCount + count

		if currentFile == "" {
			continue
		}
		for i := 0; i < count; i++ {
			result[currentFile] = append(result[currentFile], start+i)
		}
	}
	return result, nil
}

func hunkCount(raw, line string) (int, error) {
	if raw == "" {
		return 1, nil
	}
	count, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("parse hunk count in %q: %w", line, err)
	}
	return count, nil
}

func diffTargetName(raw string) string {
	name := strings.TrimRight(raw, "\t")
	if name == "/dev/null" {
		return ""
	}
	if strings.HasPrefix(name, `"`) {
		unquoted, err := strconv.Unquote(name)
		if err != nil {
			return ""
		}
		name = unquoted
	}
	return strings.TrimPrefix(name, "b/")
}

type BranchNotFoundError struct{ message string }

func (e BranchNotFoundError) Error() string { return e.message }

func (BranchNotFoundError) BranchNotFound() bool { return true }

type commandError struct {
	command string
	stderr  string
	err     error
}

func (e commandError) Error() string {
	if e.stderr == "" {
		return fmt.Sprintf("git %s: %v", e.command, e.err)
	}
	return fmt.Sprintf("git %s: %s", e.command, e.stderr)
}

func (e commandError) Unwrap() error { return e.err }

func commandFailure(command string, err error) error {
	failure := commandError{command: command, err: err}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		failure.stderr = firstLineOf(string(exit.Stderr))
	}
	return failure
}

func firstLineOf(text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(first)
}

func exitedWith(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}
