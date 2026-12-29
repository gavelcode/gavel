package buildoutput

import "strings"

const (
	execrootMarker = "execroot/_main/"
	bazelOutPrefix = "bazel-out/"
	bazelBinDir    = "/bin/"
)

func WorkspaceName(text string) (string, bool) {
	if idx := strings.Index(text, execrootMarker); idx != -1 {
		text = text[idx+len(execrootMarker):]
	}
	rest, ok := strings.CutPrefix(text, bazelOutPrefix)
	if !ok {
		return text, false
	}
	config, tail, ok := strings.Cut(rest, bazelBinDir)
	if !ok || config == "" || strings.Contains(config, "/") || tail == "" {
		return text, false
	}
	return tail, true
}
