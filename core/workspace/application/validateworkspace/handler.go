package validateworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
)

const bazelNotAsked = "Bazel was not asked because of the problems above: correct them and run gavel validate again, because Bazel may refuse more."

type StructureVerifier interface {
	VerifyStructure(workspace string, selection map[string][]string) ([]string, error)
	VerifyStructureWithoutTooling(workspace string) ([]string, error)
	VerifyByHand(workspace string) ([]string, error)
}

type Loader interface {
	Execute(ctx context.Context, query loaddeclaration.Query) (loaddeclaration.Result, error)
}

type Projects interface {
	Execute(ctx context.Context, query showprojects.Query) (showprojects.Result, error)
}

type BaselineFolders interface {
	OfNobody(workspace string, declared []string) ([]string, error)
}

type BazelFiles interface {
	CheckFiles(ctx context.Context, workspace string, configs []string, namedIn string) ([]string, error)
}

type UnreadableFiles interface {
	VerifyUnreadable(workspace string) ([]string, error)
}

type ArchitectureFile interface {
	LoadPolicy(workspace string) (archpolicy.Policy, error)
}

type InitRehearsal interface {
	Rehearse(ctx context.Context, workspace, declared string) error
}

type Checks struct {
	Bazel        BazelFiles
	Unreadable   UnreadableFiles
	Architecture ArchitectureFile
	Init         InitRehearsal
}

type Handler struct {
	verifier   StructureVerifier
	loader     Loader
	projects   Projects
	folders    BaselineFolders
	bazel      BazelFiles
	unreadable UnreadableFiles
	archFile   ArchitectureFile
	init       InitRehearsal
}

func NewHandler(verifier StructureVerifier, loader Loader, projects Projects, folders BaselineFolders, checks Checks) *Handler {
	if verifier == nil {
		panic("validateworkspace: structure verifier must not be nil")
	}
	if loader == nil {
		panic("validateworkspace: loader must not be nil")
	}
	if projects == nil {
		panic("validateworkspace: projects must not be nil")
	}
	if folders == nil {
		panic("validateworkspace: baseline folders must not be nil")
	}
	if checks.Bazel == nil {
		panic("validateworkspace: bazel files must not be nil")
	}
	if checks.Unreadable == nil {
		panic("validateworkspace: unreadable files must not be nil")
	}
	if checks.Architecture == nil {
		panic("validateworkspace: architecture file must not be nil")
	}
	if checks.Init == nil {
		panic("validateworkspace: init rehearsal must not be nil")
	}
	return &Handler{verifier: verifier, loader: loader, projects: projects, folders: folders, bazel: checks.Bazel, unreadable: checks.Unreadable, archFile: checks.Architecture, init: checks.Init}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	var result Result
	var options []loaddeclaration.QueryOption
	if query.ConfigPath() != "" {
		options = append(options, loaddeclaration.WithConfigPath(query.ConfigPath()))
	}
	loadQuery, err := loaddeclaration.NewQuery(query.Workspace(), options...)
	if err != nil {
		return Result{}, fmt.Errorf("validate the workspace: %w", err)
	}
	loaded, loadErr := h.loader.Execute(ctx, loadQuery)
	if loadErr != nil {
		result.ConfigPath = loaddeclaration.DeclarationPath(query.Workspace(), query.ConfigPath(), loadErr)
		result.Repair = loaddeclaration.CreateCommand(result.ConfigPath)
		result.Issues = append(result.Issues, declarationIssue(result.ConfigPath, loadErr))
	} else {
		result.ConfigPath = relativeTo(query.Workspace(), loaded.ConfigPath)
		result.Repair = loaddeclaration.ReapplyCommand(result.ConfigPath)
	}

	structure, err := h.verifyStructure(query.Workspace(), loaded, loadErr)
	if err != nil {
		return Result{}, err
	}
	for _, text := range structure {
		result.Issues = append(result.Issues, Issue{Kind: Structure, Text: text})
	}

	byHand, err := h.verifier.VerifyByHand(query.Workspace())
	if err != nil {
		return Result{}, fmt.Errorf("verify what only a person can repair in the workspace: %w", err)
	}
	for _, text := range byHand {
		result.Issues = append(result.Issues, Issue{Kind: ByHand, Text: text})
	}
	unreadable, err := h.unreadableFiles(query.Workspace())
	if err != nil {
		return Result{}, err
	}
	for _, text := range unreadable {
		result.Issues = append(result.Issues, Issue{Kind: ByHand, Text: strings.ReplaceAll(text, query.Workspace()+"/", "")})
	}

	if loadErr == nil {
		result.Issues = append(result.Issues, architectureIssues(loaded.View)...)
		result.Libraries = append(result.Libraries, libraryLayers(loaded.View)...)
		if err := h.checkBaselines(ctx, query, &result); err != nil {
			return Result{}, err
		}
	} else {
		result.Issues = append(result.Issues, h.architectureAlone(query.Workspace())...)
	}
	h.rehearseInit(ctx, query, loaded, loadErr, unreadable, &result)
	h.askBazel(ctx, query, loaded, &result)
	return result, nil
}

func (h *Handler) unreadableFiles(workspace string) ([]string, error) {
	found, err := h.unreadable.VerifyUnreadable(workspace)
	if err != nil {
		return nil, fmt.Errorf("verify the files of the workspace that cannot be read: %w", err)
	}
	return found, nil
}

func (h *Handler) architectureAlone(workspace string) []Issue {
	_, err := h.archFile.LoadPolicy(workspace)
	if err == nil || errors.Is(err, loaddeclaration.ErrNoArchPolicy) {
		return nil
	}
	return []Issue{{Kind: Architecture, Text: ".gavel/architecture.yml cannot be used: " + err.Error()}}
}

func (h *Handler) rehearseInit(ctx context.Context, query Query, loaded loaddeclaration.Result, loadErr error, unreadable []string, result *Result) {
	result.InitRepairs = loadErr == nil && len(unreadable) == 0
	if !result.InitRepairs || !wantsInit(result.Issues) {
		return
	}
	refusal := h.init.Rehearse(ctx, query.Workspace(), result.ConfigPath)
	if refusal == nil {
		return
	}
	result.InitRepairs = false
	if errors.Is(refusal, initworkspace.ErrMissingArchitecture) || errors.Is(refusal, initworkspace.ErrUnusableArchitecture) {
		return
	}
	text := strings.ReplaceAll(refusal.Error(), query.Workspace()+"/", "")
	result.Issues = append(result.Issues, Issue{Kind: ByHand, Text: "gavel init would stop: " + text})
}

func wantsInit(issues []Issue) bool {
	for _, issue := range issues {
		if issue.Kind == Structure || issue.Kind == MissingArchitecture {
			return true
		}
	}
	return false
}

func (h *Handler) askBazel(ctx context.Context, query Query, loaded loaddeclaration.Result, result *Result) {
	for _, issue := range result.Issues {
		if issue.Kind == Structure || issue.Kind == ByHand {
			result.Notes = append(result.Notes, bazelNotAsked)
			return
		}
	}
	problems, err := h.bazel.CheckFiles(ctx, query.Workspace(), loaded.View.BazelConfigs, result.ConfigPath)
	if err != nil {
		result.Issues = append(result.Issues, Issue{Kind: BazelUnchecked, Text: "the Bazel files could not be checked: " + err.Error()})
		return
	}
	for _, problem := range problems {
		result.Issues = append(result.Issues, Issue{Kind: BazelRefuses, Text: "Bazel refuses the workspace: " + problem})
	}
}

func (h *Handler) checkBaselines(ctx context.Context, query Query, result *Result) error {
	var options []showprojects.QueryOption
	if query.ConfigPath() != "" {
		options = append(options, showprojects.WithGivenConfigPath(query.ConfigPath()))
	}
	shown, err := showprojects.NewQuery(query.Workspace(), options...)
	if err != nil {
		return fmt.Errorf("read the baselines of the workspace: %w", err)
	}
	projects, err := h.projects.Execute(ctx, shown)
	if err != nil {
		return fmt.Errorf("read the baselines of the workspace: %w", err)
	}
	declared := make([]string, 0, len(projects.Projects))
	for _, project := range projects.Projects {
		declared = append(declared, project.Project.Name)
		if project.Baseline.Unreadable != "" {
			result.Issues = append(result.Issues, Issue{Kind: Baseline, Text: "the baseline of project " + project.Project.Name + " cannot be read: " + project.Baseline.Unreadable})
		}
	}
	folders, err := h.folders.OfNobody(query.Workspace(), declared)
	if err != nil {
		return fmt.Errorf("list the baselines of the workspace: %w", err)
	}
	for _, folder := range folders {
		result.Notes = append(result.Notes, fmt.Sprintf(".gavel/baseline/%s is of no declared project, so no run reads it (the declared projects are: %s): rename it to the project it is of, or delete it", folder, strings.Join(declared, ", ")))
	}
	return nil
}

func (h *Handler) verifyStructure(workspace string, loaded loaddeclaration.Result, loadErr error) ([]string, error) {
	if loadErr != nil {
		issues, err := h.verifier.VerifyStructureWithoutTooling(workspace)
		if err != nil {
			return nil, fmt.Errorf("verify the structure of the workspace: %w", err)
		}
		return issues, nil
	}
	issues, err := h.verifier.VerifyStructure(workspace, loaded.Declaration.Selection())
	if err != nil {
		return nil, fmt.Errorf("verify the structure of the workspace: %w", err)
	}
	return issues, nil
}

func declarationIssue(shown string, err error) Issue {
	if errors.Is(err, fs.ErrNotExist) {
		return Issue{Kind: MissingDeclaration, Text: shown + " not found"}
	}
	return Issue{Kind: Declaration, Text: shown + " cannot be used: " + loaddeclaration.Reason(err)}
}

func relativeTo(workspace, path string) string {
	relative, err := filepath.Rel(workspace, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}

func architectureIssues(view loaddeclaration.WorkspaceView) []Issue {
	if view.ArchPolicyError == "" {
		return nil
	}
	kind := Architecture
	if view.ArchPolicyMissing {
		kind = MissingArchitecture
	}
	return []Issue{{Kind: kind, Text: ".gavel/architecture.yml cannot be used: " + view.ArchPolicyError}}
}

func libraryLayers(view loaddeclaration.WorkspaceView) []string {
	if view.ArchPolicy == nil {
		return nil
	}
	var libraries []string
	for _, layer := range view.ArchPolicy.Layers {
		if layer.Library {
			libraries = append(libraries, layer.Name)
		}
	}
	return libraries
}
