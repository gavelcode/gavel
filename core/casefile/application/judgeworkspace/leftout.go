package judgeworkspace

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"sort"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/dossier"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type lookingFor struct {
	Workspace     string
	TenantID      string
	ProjectID     string
	Branch        string
	TargetPattern string
	Excludes      []string
}

type leftOut struct {
	Baselines preparebaseline.BaselineRepository
	Files     WorkspaceFiles
	Resolver  TargetResolver
	Log       *slog.Logger
}

func (l leftOut) Find(ctx context.Context, looking lookingFor, collected collectevidence.Result) []finalize.NotLookedAt {
	reference, found := l.reference(ctx, looking)
	if !found {
		return nil
	}
	observed, ok := l.observed(ctx, looking, collected)
	if !ok {
		return nil
	}
	findings, violations := observed.WhatItWouldResolveOf(reference)
	left := slices.Concat(
		l.findingsLeftOut(ctx, looking, collected, findings),
		l.violationsLeftOut(looking, collected.PackagesBySource, violations),
	)
	sort.Slice(left, func(i, j int) bool {
		if left[i].Source != left[j].Source {
			return left[i].Source < left[j].Source
		}
		return left[i].Place < left[j].Place
	})
	return left
}

func (l leftOut) reference(ctx context.Context, looking lookingFor) (standing.Standing, bool) {
	tenantID, err := tenant.ParseTenantID(looking.TenantID)
	if err != nil {
		return standing.Standing{}, false
	}
	projectID, err := projectvo.ParseProjectID(looking.ProjectID)
	if err != nil {
		return standing.Standing{}, false
	}
	branch, err := casefilevo.NewBranch(looking.Branch)
	if err != nil {
		return standing.Standing{}, false
	}
	held, err := l.Baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if err != nil {
		return standing.Standing{}, false
	}
	return held.Standing(), true
}

func (l leftOut) observed(ctx context.Context, looking lookingFor, collected collectevidence.Result) (standing.Standing, bool) {
	submissions := make([]dossier.Submission, 0, len(collected.Evidences))
	for _, each := range collected.Evidences {
		held, err := evidencedto.EvidenceToDomain(each)
		if err != nil {
			l.Log.WarnContext(ctx, "could not tell what the run looked at; what nobody looked at is not asked about", "error", err)
			return standing.Standing{}, false
		}
		submissions = append(submissions, dossier.Submitted(held.Source(), held.Content()))
	}
	made, err := dossier.Of(submissions)
	if err != nil {
		l.Log.WarnContext(ctx, "could not tell what the run looked at; what nobody looked at is not asked about", "error", err)
		return standing.Standing{}, false
	}
	scope, err := createcasefile.ScopeOf(looking.TargetPattern, looking.Excludes)
	if err != nil {
		return standing.Standing{}, false
	}
	observed, err := made.LookingAt(scope).Standing()
	if err != nil {
		l.Log.WarnContext(ctx, "could not tell what the run looked at; what nobody looked at is not asked about", "error", err)
		return standing.Standing{}, false
	}
	return observed, true
}

func (l leftOut) findingsLeftOut(ctx context.Context, looking lookingFor, collected collectevidence.Result, asked []standing.Origin) []finalize.NotLookedAt {
	bySource := make(map[string][]string)
	var sources []string
	for _, origin := range asked {
		source, _ := origin.Source()
		place, _ := origin.Place()
		if l.fileIsGone(looking.Workspace, place) {
			continue
		}
		if _, listed := bySource[source.String()]; !listed {
			sources = append(sources, source.String())
		}
		bySource[source.String()] = append(bySource[source.String()], place)
	}
	var left []finalize.NotLookedAt
	for _, source := range sources {
		for _, place := range l.notRead(ctx, looking, source, collected, bySource[source]) {
			left = append(left, finalize.NotLookedAt{Source: source, Place: place})
		}
	}
	return left
}

func (l leftOut) notRead(ctx context.Context, looking lookingFor, source string, collected collectevidence.Result, files []string) []string {
	labels := collected.LabelsBySource[source]
	if packages, bridged := collected.PackagesBySource[source]; bridged && len(labels) == 0 {
		return slices.DeleteFunc(slices.Clone(files), func(file string) bool {
			owner, owned := l.packageOf(looking.Workspace, file)
			return owned && slices.Contains(packages, owner)
		})
	}
	if len(labels) == 0 {
		return files
	}
	read, err := l.Resolver.FilesListedBy(ctx, looking.Workspace, labels, files)
	if err != nil {
		l.Log.WarnContext(ctx, "could not ask Bazel which files the tool looked at; nothing it was asked about is resolved", "tool", source, "error", err)
		return files
	}
	var notRead []string
	for _, file := range files {
		if !read[file] {
			notRead = append(notRead, file)
		}
	}
	return notRead
}

func (l leftOut) violationsLeftOut(looking lookingFor, packages map[string][]string, asked []standing.Origin) []finalize.NotLookedAt {
	var left []finalize.NotLookedAt
	for _, origin := range asked {
		source, _ := origin.Source()
		place, _ := origin.Place()
		if !l.hasBuildFile(looking.Workspace, place) {
			continue
		}
		if !slices.Contains(packages[source.String()], place) {
			left = append(left, finalize.NotLookedAt{Source: source.String(), Place: place})
		}
	}
	return left
}

func (l leftOut) fileIsGone(workspace, file string) bool {
	_, err := l.Files.KindOf(filepath.Join(workspace, file))
	return errors.Is(err, fs.ErrNotExist)
}

func (l leftOut) hasBuildFile(workspace, directory string) bool {
	for _, name := range []string{"BUILD.bazel", "BUILD"} {
		if _, err := l.Files.KindOf(filepath.Join(workspace, directory, name)); err == nil {
			return true
		}
	}
	return false
}

func (l leftOut) packageOf(workspace, file string) (string, bool) {
	directory := path.Dir(file)
	for {
		if directory == "." {
			return "", l.hasBuildFile(workspace, "")
		}
		if l.hasBuildFile(workspace, directory) {
			return directory, true
		}
		directory = path.Dir(directory)
	}
}
