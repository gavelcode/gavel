package loadgavelspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
)

type Handler struct {
	finder     Finder
	rules      ProjectRules
	tools      KnownTools
	archLoader ArchPolicyLoader
	log        *slog.Logger
}

func NewHandler(finder Finder, rules ProjectRules, tools KnownTools, opts ...HandlerOption) *Handler {
	if finder == nil {
		panic("loadgavelspace: finder must not be nil")
	}
	if rules == nil {
		panic("loadgavelspace: project rules must not be nil")
	}
	if tools == nil {
		panic("loadgavelspace: known tools must not be nil")
	}
	h := &Handler{finder: finder, rules: rules, tools: tools, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

type HandlerOption func(*Handler)

func WithArchPolicyLoader(loader ArchPolicyLoader) HandlerOption {
	return func(h *Handler) { h.archLoader = loader }
}

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	found, err := h.finder.Load(query.Workspace(), query.ConfigPath())
	if err != nil {
		return Result{}, fmt.Errorf("load workspace: %w", err)
	}
	declared := found.Declaration
	server, err := declared.Workspace().Server().GivenByHand(query.ServerAddress(), query.ServerToken())
	if err != nil {
		return Result{}, fmt.Errorf("load workspace: --server: %w", err)
	}

	var archPolicyError string
	missingArchPolicy := false
	if h.archLoader != nil {
		policy, err := h.archLoader.LoadPolicy(query.Workspace())
		switch {
		case errors.Is(err, ErrNoArchPolicy):
			missingArchPolicy = true
			h.log.DebugContext(ctx, "no architecture policy", "reason", err)
		case err != nil:
			archPolicyError = err.Error()
			h.log.DebugContext(ctx, "the architecture policy cannot be read", "reason", err)
		default:
			declared = declared.GovernedBy(policy)
			h.log.DebugContext(ctx, "architecture policy loaded", "layers", len(policy.Layers()), "rules", len(policy.DenyRules()))
		}
	}

	projects := declared.Projects().List()
	drafts := make([]ProjectDraft, 0, len(projects))
	for index, project := range projects {
		if err := RequireKnownTools(h.tools, project.Plan().Selection()); err != nil {
			return Result{}, fmt.Errorf("load workspace: %w", NewDeclarationError(found.ConfigPath, fmt.Errorf("%w: projects[%d] %q: %w", ErrInvalidDeclaration, index, project.Name(), err)))
		}
		draft, err := h.rules.Preview(found.TenantID, project)
		if err != nil {
			var fault *FileError
			if errors.As(err, &fault) {
				return Result{}, fmt.Errorf("load workspace: %w", NewDeclarationError(found.ConfigPath, fmt.Errorf("%w: %w", ErrInvalidDeclaration, fault)))
			}
			return Result{}, fmt.Errorf("load workspace: %w", NewDeclarationError(found.ConfigPath, fmt.Errorf("%w: projects[%d] %q: %w", ErrInvalidDeclaration, index, project.Name(), err)))
		}
		drafts = append(drafts, draft)
	}

	if filter := query.ProjectFilter(); filter != "" {
		index := indexByName(projects, filter)
		selected, known := declared.Only(filter)
		if !known {
			return Result{}, fmt.Errorf("%w: project %q not found in config", ErrInvalidQuery, filter)
		}
		declared, drafts = selected, drafts[index:index+1]
	}

	view := buildView(found.TenantID, declared, server, drafts)
	view.ArchPolicyError = archPolicyError
	if archPolicyError != "" {
		view.UnjudgeableProjects = namesOf(declared.Projects().List())
	}
	if need, lacking := declared.LackingArchitecture(); lacking && missingArchPolicy {
		view.ArchPolicyMissing = true
		view.UnjudgeableProjects = need.Projects()
		view.ArchPolicyError = "it does not exist, and " + need.Sentence() + ": write it, or " + need.TakeOut()
	}
	return Result{ConfigPath: found.ConfigPath, View: view, Declaration: declared}, nil
}

func indexByName(projects []declaredproject.Project, name string) int {
	for index, project := range projects {
		if project.Name() == name {
			return index
		}
	}
	return -1
}

func namesOf(projects []declaredproject.Project) []string {
	names := make([]string, 0, len(projects))
	for _, project := range projects {
		names = append(names, project.Name())
	}
	return names
}
