package judgeworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/targetscope"
)

type FileKind int

const (
	KindFile FileKind = iota
	KindDirectory
)

type WorkspaceFiles interface {
	ResolveLinks(path string) (string, error)
	KindOf(path string) (FileKind, error)
}

var (
	errProjectOutOfScope         = errors.New("project outside target-file scope")
	ErrTargetFileExcluded        = errors.New("target file excluded by project")
	ErrNoProjectCoversTargetFile = errors.New("no project covers the target file")
)

type NoTargetBuildsFileError struct{ File string }

func (e NoTargetBuildsFileError) Error() string {
	return fmt.Sprintf("no Bazel target builds %s: Gavel does not analyse it, and neither does CI. If it is code, add it to a target of its BUILD file and try again", e.File)
}

type NobodyAnalysesFileError struct {
	File     string
	Projects []string
}

func (e NobodyAnalysesFileError) Error() string {
	return nobodyLooksAtFile(strings.Join(e.Projects, ", "), e.File)
}

type NotJudgedError struct {
	Project string
	Reason  string
	Cause   error
}

func (e NotJudgedError) Error() string {
	return fmt.Sprintf("project %s was not judged: %s", e.Project, e.Reason)
}

func (e NotJudgedError) Unwrap() error { return e.Cause }

type NothingToJudgeError struct{ Project string }

func (e NothingToJudgeError) Error() string {
	return fmt.Sprintf("no analyzer and no test produced anything for project %s, so there is nothing to judge: enable tools for it in gavel.yaml", e.Project)
}

func nobodyLooksAtFile(projects, file string) string {
	return fmt.Sprintf("No analyzer of %s looks at %s: no finding is not a clean file.", projects, file)
}

type targetFiles struct {
	Files    WorkspaceFiles
	Resolver TargetResolver
	Log      *slog.Logger
}

func (t targetFiles) InWorkspace(workspace, file string) (string, error) {
	if strings.TrimSpace(file) == "" {
		return "", errors.New("target file must not be empty")
	}
	absolute := file
	if !filepath.IsAbs(absolute) {
		absolute = filepath.Join(workspace, absolute)
	}
	absolute = filepath.Clean(absolute)

	relative, inside := t.relativeToWorkspace(workspace, absolute)
	if !inside {
		return "", fmt.Errorf("target file %s is outside the workspace %s", file, workspace)
	}
	kind, err := t.Files.KindOf(filepath.Join(workspace, relative))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("target file %s does not exist in the workspace %s", relative, workspace)
	case err != nil:
		return "", fmt.Errorf("target file %s: %w", relative, err)
	case kind == KindDirectory:
		return "", fmt.Errorf("target file %s is a directory, not a file", relative)
	}
	return relative, nil
}

func (t targetFiles) relativeToWorkspace(workspace, absolute string) (string, bool) {
	roots := []string{filepath.Clean(workspace)}
	if real, err := t.Files.ResolveLinks(workspace); err == nil {
		roots = append(roots, real)
	}
	paths := []string{absolute}
	if realParent, err := t.Files.ResolveLinks(filepath.Dir(absolute)); err == nil {
		paths = append(paths, filepath.Join(realParent, filepath.Base(absolute)))
	}
	for _, root := range roots {
		for _, path := range paths {
			relative, err := filepath.Rel(root, path)
			if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				continue
			}
			return filepath.ToSlash(relative), true
		}
	}
	return "", false
}

func (t targetFiles) Narrow(ctx context.Context, workspace string, project declaredworkspace.Project, targetFile string) ([]string, error) {
	ownerTarget, err := t.Resolver.FindOwnerTarget(ctx, workspace, targetFile)
	var buildsNothing interface{ BuildsNothing() bool }
	if errors.As(err, &buildsNothing) {
		return nil, NoTargetBuildsFileError{File: targetFile}
	}
	if err != nil {
		return nil, fmt.Errorf("find owner target: %w", err)
	}
	patterns, err := targetscope.ParsePatterns([]string{project.TargetPattern})
	if err != nil {
		return nil, fmt.Errorf("read the pattern of project %s: %w", project.Name, err)
	}
	excludes, err := targetscope.ParsePatterns(project.ExcludePatterns)
	if err != nil {
		return nil, fmt.Errorf("read the excludes of project %s: %w", project.Name, err)
	}
	projectScope := targetscope.Of(patterns, excludes)
	scoped := projectScope.Narrow([]string{ownerTarget})
	if len(scoped) == 0 {
		t.Log.DebugContext(ctx, "target-file outside project scope, skipping", "file", targetFile, "target", ownerTarget, "project", project.Name)
		if projectScope.ContainsTarget(ownerTarget) {
			return nil, ErrTargetFileExcluded
		}
		return nil, errProjectOutOfScope
	}
	listed, err := t.Resolver.ListsAsSource(ctx, workspace, ownerTarget, targetFile)
	if err != nil {
		return nil, fmt.Errorf("find out whether a target takes %s as a source: %w", targetFile, err)
	}
	if !listed || !toolsReadFile(project, targetFile) {
		return nil, NobodyAnalysesFileError{File: targetFile, Projects: []string{project.Name}}
	}
	t.Log.DebugContext(ctx, "target-file analysis", "file", targetFile, "target", ownerTarget)
	return scoped, nil
}

var languageOfExtension = map[string]string{
	".go":   "go",
	".rs":   "rust",
	".py":   "python",
	".java": "java",
	".ts":   "typescript",
	".tsx":  "typescript",
}

const commonTooling = "common"

func toolsReadFile(project declaredworkspace.Project, file string) bool {
	if len(project.ToolSelection) == 0 || len(project.ToolSelection[commonTooling]) > 0 {
		return true
	}
	language, known := languageOfExtension[strings.ToLower(filepath.Ext(file))]
	return known && len(project.ToolSelection[language]) > 0
}
