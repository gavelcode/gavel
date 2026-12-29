package loaddeclaration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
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
		panic("loaddeclaration: finder must not be nil")
	}
	if rules == nil {
		panic("loaddeclaration: project rules must not be nil")
	}
	if tools == nil {
		panic("loaddeclaration: known tools must not be nil")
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
			return Result{}, fmt.Errorf("%w: project %q is not declared; the declared projects are: %s", ErrInvalidQuery, filter, strings.Join(namesOf(projects), ", "))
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
	if view.ArchPolicyError != "" {
		view.ArchPolicyStops = stoppedRuns(view.UnjudgeableProjects, len(view.Projects))
	}
	return Result{ConfigPath: found.ConfigPath, View: view, Declaration: declared}, nil
}

func stoppedRuns(unjudgeable []string, projects int) string {
	switch {
	case len(unjudgeable) == 0:
		return "gavel judge does not run until it is fixed"
	case len(unjudgeable) >= projects:
		return "gavel judge does not run for any project until it is fixed"
	default:
		return "gavel judge does not run for " + strings.Join(unjudgeable, ", ") + " until it is fixed, nor without --project; the other projects can be judged one at a time with --project"
	}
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
