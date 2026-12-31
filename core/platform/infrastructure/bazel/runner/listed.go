package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (b *Bazel) FilesListedBy(ctx context.Context, workspace string, labels []string, files []string) (map[string]bool, error) {
	read := make(map[string]bool, len(files))
	for _, file := range files {
		read[file] = false
	}
	if len(labels) == 0 || len(files) == 0 {
		return read, nil
	}
	owner, err := quotedSet(labels)
	if err != nil {
		return nil, err
	}
	paths, err := b.pathsListed(ctx, workspace, `kind("source file", deps(`+owner+`))`)
	if err != nil {
		return nil, fmt.Errorf("bazel query of the files that the targets reach: %w", err)
	}
	for _, path := range paths {
		if _, asked := read[path]; asked {
			read[path] = true
		}
	}
	return read, nil
}

func quotedSet(labels []string) (string, error) {
	words := make([]string, 0, len(labels))
	for _, label := range labels {
		word, ok := quoteQueryWord(label)
		if !ok {
			return "", fmt.Errorf("bazel query: the label %s contains both quote characters and cannot be written in a Bazel query", label)
		}
		words = append(words, word)
	}
	return "set(" + strings.Join(words, " ") + ")", nil
}

func (b *Bazel) pathsListed(ctx context.Context, workspace, expression string) ([]string, error) {
	queryFile, err := newBuildEventFile("gavel-query-")
	if err != nil {
		return nil, err
	}
	defer b.removeScratch(ctx, queryFile)
	path := filepath.Join(filepath.Dir(queryFile), "query.txt")
	if err := os.WriteFile(path, []byte(expression), 0o600); err != nil {
		return nil, fmt.Errorf("write the query: %w", err)
	}
	args := withPlainText("query", "--noimplicit_deps", "--notool_deps", "--query_file="+path, "--output=label")
	stdout, stderr, err := b.runner.Run(ctx, workspace, "bazel", args...)
	if err != nil {
		if ctx.Err() != nil {
			return nil, runFailure(ctx, AnalysisConfig{}, args, err, string(stderr), buildFailures{})
		}
		return nil, fmt.Errorf("%w\n%s", err, string(stderr))
	}
	labels := parseQueryLabels(stdout)
	paths := make([]string, 0, len(labels))
	for _, label := range labels {
		if path, ok := pathOfFileLabel(label); ok {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func pathOfFileLabel(label string) (string, bool) {
	rest, local := strings.CutPrefix(label, "//")
	if !local {
		return "", false
	}
	pkg, name, found := strings.Cut(rest, ":")
	if !found {
		return "", false
	}
	if pkg == "" {
		return name, true
	}
	return pkg + "/" + name, true
}
