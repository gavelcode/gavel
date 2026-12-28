package validateworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
)

const defaultDeclaration = ".gavel/gavel.yaml"

type StructureVerifier interface {
	VerifyStructure(workspace string, tooling []string) ([]string, error)
	VerifyStructureWithoutTooling(workspace string) ([]string, error)
}

type Loader interface {
	Execute(ctx context.Context, query loadgavelspace.Query) (loadgavelspace.Result, error)
}

type Handler struct {
	verifier StructureVerifier
	loader   Loader
}

func NewHandler(verifier StructureVerifier, loader Loader) *Handler {
	if verifier == nil {
		panic("validateworkspace: structure verifier must not be nil")
	}
	if loader == nil {
		panic("validateworkspace: loader must not be nil")
	}
	return &Handler{verifier: verifier, loader: loader}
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
		result.ConfigPath = declarationPath(query, loadErr)
		result.Issues = append(result.Issues, declarationIssue(result.ConfigPath, loadErr))
	} else {
		result.ConfigPath = relativeTo(query.Workspace(), loaded.ConfigPath)
	}

	structure, err := h.verifyStructure(query.Workspace(), loaded, loadErr)
	if err != nil {
		return Result{}, err
	}
	for _, text := range structure {
		result.Issues = append(result.Issues, Issue{Kind: Structure, Text: text})
	}

	if loadErr == nil {
		result.Issues = append(result.Issues, architectureIssues(loaded.View)...)
		result.Libraries = append(result.Libraries, libraryLayers(loaded.View)...)
	}
	return result, nil
}

func (h *Handler) verifyStructure(workspace string, loaded loadgavelspace.Result, loadErr error) ([]string, error) {
	if loadErr != nil {
		issues, err := h.verifier.VerifyStructureWithoutTooling(workspace)
		if err != nil {
			return nil, fmt.Errorf("verify the structure of the workspace: %w", err)
		}
		return issues, nil
	}
	issues, err := h.verifier.VerifyStructure(workspace, loaded.Declaration.Tooling())
	if err != nil {
		return nil, fmt.Errorf("verify the structure of the workspace: %w", err)
	}
	return issues, nil
}

func declarationPath(query Query, err error) string {
	path := query.ConfigPath()
	var declaration *loadgavelspace.DeclarationError
	if errors.As(err, &declaration) {
		path = declaration.Path()
	}
	if path == "" {
		return defaultDeclaration
	}
	return relativeTo(query.Workspace(), path)
}

func declarationIssue(shown string, err error) Issue {
	if errors.Is(err, fs.ErrNotExist) {
		return Issue{Kind: MissingDeclaration, Text: shown + " not found"}
	}
	return Issue{Kind: Declaration, Text: shown + " cannot be used: " + reasonOf(err)}
}

func reasonOf(err error) string {
	var declaration *loadgavelspace.DeclarationError
	if errors.As(err, &declaration) {
		err = declaration
	}
	reason := err.Error()
	sentinel := loadgavelspace.ErrInvalidDeclaration.Error() + ": "
	for strings.HasPrefix(reason, sentinel) {
		reason = strings.TrimPrefix(reason, sentinel)
	}
	return reason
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
