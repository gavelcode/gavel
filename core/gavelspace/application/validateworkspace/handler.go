package validateworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/showprojects"
)

type StructureVerifier interface {
	VerifyStructure(workspace string, selection map[string][]string) ([]string, error)
	VerifyStructureWithoutTooling(workspace string) ([]string, error)
	VerifyByHand(workspace string) ([]string, error)
}

type Loader interface {
	Execute(ctx context.Context, query loadgavelspace.Query) (loadgavelspace.Result, error)
}

type Projects interface {
	Execute(ctx context.Context, query showprojects.Query) (showprojects.Result, error)
}

type BaselineFolders interface {
	Names(workspace string) ([]string, error)
}

type Handler struct {
	verifier StructureVerifier
	loader   Loader
	projects Projects
	folders  BaselineFolders
}

func NewHandler(verifier StructureVerifier, loader Loader, projects Projects, folders BaselineFolders) *Handler {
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
	return &Handler{verifier: verifier, loader: loader, projects: projects, folders: folders}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	var result Result
	var options []loadgavelspace.QueryOption
	if query.ConfigPath() != "" {
		options = append(options, loadgavelspace.WithConfigPath(query.ConfigPath()))
	}
	loadQuery, err := loadgavelspace.NewQuery(query.Workspace(), options...)
	if err != nil {
		return Result{}, fmt.Errorf("validate the workspace: %w", err)
	}
	loaded, loadErr := h.loader.Execute(ctx, loadQuery)
	if loadErr != nil {
		result.ConfigPath = loadgavelspace.DeclarationPath(query.Workspace(), query.ConfigPath(), loadErr)
		result.Repair = loadgavelspace.CreateCommand(result.ConfigPath)
		result.Issues = append(result.Issues, declarationIssue(result.ConfigPath, loadErr))
	} else {
		result.ConfigPath = relativeTo(query.Workspace(), loaded.ConfigPath)
		result.Repair = loadgavelspace.ReapplyCommand(result.ConfigPath)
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

	if loadErr == nil {
		result.Issues = append(result.Issues, architectureIssues(loaded.View)...)
		result.Libraries = append(result.Libraries, libraryLayers(loaded.View)...)
		if err := h.checkBaselines(ctx, query, &result); err != nil {
			return Result{}, err
		}
	}
	return result, nil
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
	folders, err := h.folders.Names(query.Workspace())
	if err != nil {
		return fmt.Errorf("list the baselines of the workspace: %w", err)
	}
	for _, folder := range folders {
		if !slices.Contains(declared, folder) {
			result.Notes = append(result.Notes, fmt.Sprintf(".gavel/baseline/%s is of no declared project, so no run reads it (the declared projects are: %s): rename it to the project it is of, or delete it", folder, strings.Join(declared, ", ")))
		}
	}
	return nil
}

func (h *Handler) verifyStructure(workspace string, loaded loadgavelspace.Result, loadErr error) ([]string, error) {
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
	return Issue{Kind: Declaration, Text: shown + " cannot be used: " + loadgavelspace.Reason(err)}
}

func relativeTo(workspace, path string) string {
	relative, err := filepath.Rel(workspace, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}

func architectureIssues(view loadgavelspace.WorkspaceView) []Issue {
	if view.ArchPolicyError == "" {
		return nil
	}
	kind := Architecture
	if view.ArchPolicyMissing {
		kind = MissingArchitecture
	}
	return []Issue{{Kind: kind, Text: ".gavel/architecture.yml cannot be used: " + view.ArchPolicyError}}
}

func libraryLayers(view loadgavelspace.WorkspaceView) []string {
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
