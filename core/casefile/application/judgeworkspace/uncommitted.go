package judgeworkspace

import (
	"context"
	"errors"
	"log/slog"
	"path"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
)

var judgingFiles = []string{"BUILD", "BUILD.bazel", "MODULE.bazel", "WORKSPACE", "WORKSPACE.bazel", ".bazelrc", ".bazelversion", ".bazelignore"}

const (
	gavelFolder    = ".gavel/"
	writtenByGavel = ".gavel/baseline/"
	resultsOfGavel = ".gavel/results/"
	writtenByBazel = "MODULE.bazel.lock"
	starlarkSuffix = ".bzl"
)

func writtenByTheTools(file string) bool {
	return strings.HasPrefix(file, writtenByGavel) || strings.HasPrefix(file, resultsOfGavel) || path.Base(file) == writtenByBazel
}

func sayingHowToJudge(file string) bool {
	return strings.HasPrefix(file, gavelFolder) || strings.HasSuffix(file, starlarkSuffix) || slices.Contains(judgingFiles, path.Base(file))
}

type uncommittedChanges struct {
	Source   SourceContext
	Resolver TargetResolver
	Log      *slog.Logger
}

func (u uncommittedChanges) Find(ctx context.Context, workspace string, projects []declaredworkspace.Project, commitAndBranchGiven bool) ([]string, error) {
	tracked, untracked, err := u.Source.Changes(ctx, workspace)
	if err != nil {
		var without interface{ WithoutGit() bool }
		if commitAndBranchGiven && errors.As(err, &without) && without.WithoutGit() {
			return nil, nil
		}
		return nil, asItIs(err)
	}
	var changed []string
	for _, file := range tracked {
		if !writtenByTheTools(file) {
			changed = append(changed, file)
		}
	}
	var unknown []string
	for _, file := range untracked {
		switch {
		case writtenByTheTools(file):
		case sayingHowToJudge(file):
			changed = append(changed, file)
		default:
			unknown = append(unknown, file)
		}
	}
	changed = append(changed, u.readByTheTargets(ctx, workspace, projects, unknown)...)
	slices.Sort(changed)
	return slices.Compact(changed), nil
}

func (u uncommittedChanges) readByTheTargets(ctx context.Context, workspace string, projects []declaredworkspace.Project, files []string) []string {
	if len(files) == 0 {
		return nil
	}
	var labels []string
	for _, project := range projects {
		if project.TargetPattern != "" && !slices.Contains(labels, project.TargetPattern) {
			labels = append(labels, project.TargetPattern)
		}
	}
	if len(labels) == 0 {
		return nil
	}
	read, err := u.Resolver.FilesListedBy(ctx, workspace, labels, files)
	if err != nil {
		u.Log.WarnContext(ctx, "could not ask which of the files that are not tracked the targets read, so they all count", "error", err)
		return files
	}
	var counted []string
	for _, file := range files {
		if read[file] {
			counted = append(counted, file)
		}
	}
	return counted
}
