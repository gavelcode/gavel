package git

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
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
		"--src-prefix=a/", "--dst-prefix=b/", "--relative", "--unified=0",
		mergeBase+"...HEAD").Output()
	if err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}

	return parseDiffOutput(string(diffOut))
}

func resolveMergeBase(ctx context.Context, workspace, baseRef string) (string, error) {
	candidates := []string{"refs/heads/" + baseRef, "refs/remotes/origin/" + baseRef}
	for _, ref := range candidates {
		if err := exec.CommandContext(ctx, "git", "-C", workspace, "show-ref", "--verify", "--quiet", ref).Run(); err != nil {
			continue
		}
		out, err := exec.CommandContext(ctx, "git", "-C", workspace, "merge-base", "--end-of-options", ref, "HEAD").Output()
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	}
	return "", fmt.Errorf("git merge-base: no common history between HEAD and %q or %q", candidates[0], candidates[1])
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
