package bazel

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"time"
)

const (
	versionTimeout = 5 * time.Second
	unknownVersion = "unknown"
	labelPrefix    = "Build label:"
)

func Version(ctx context.Context, workspace string) string {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()

	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, "bazel", "version")
	cmd.Dir = workspace
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return unknownVersion
	}
	for _, line := range strings.Split(stdout.String(), "\n") {
		if label, ok := strings.CutPrefix(line, labelPrefix); ok {
			return strings.TrimSpace(label)
		}
	}
	return unknownVersion
}
