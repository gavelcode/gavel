package loadgavelspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
)

type Handler struct {
	finder     Finder
	rules      ProjectRules
	archLoader ArchPolicyLoader
	log        *slog.Logger
}

func NewHandler(finder Finder, rules ProjectRules, opts ...HandlerOption) *Handler {
	if finder == nil {
		panic("loadgavelspace: finder must not be nil")
	}
	if rules == nil {
		panic("loadgavelspace: project rules must not be nil")
	}
	h := &Handler{finder: finder, rules: rules, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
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
	declaration, err := h.finder.Load(query.Workspace(), query.ConfigPath())
	if err != nil {
		return Result{}, fmt.Errorf("load workspace: %w", err)
	}
	declared := declaration.Workspace
	server, err := declared.Server().GivenByHand(query.ServerAddress(), query.ServerToken())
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

	tenantID := declaration.TenantID
	projects := declaration.Projects.List()
	drafts := make([]ProjectDraft, 0, len(projects))
	for index, project := range projects {
		draft, err := h.rules.Preview(tenantID, project)
		if err != nil {
			var fault *FileError
			if errors.As(err, &fault) {
				return Result{}, fmt.Errorf("load workspace: %w", NewDeclarationError(declaration.ConfigPath, fmt.Errorf("%w: %w", ErrInvalidDeclaration, fault)))
			}
			return Result{}, fmt.Errorf("load workspace: %w", NewDeclarationError(declaration.ConfigPath, fmt.Errorf("%w: projects[%d] %q: %w", ErrInvalidDeclaration, index, project.Name(), err)))
		}
		drafts = append(drafts, draft)
	}

	if query.ProjectFilter() != "" {
		index := indexByName(projects, query.ProjectFilter())
		if index < 0 {
			return Result{}, fmt.Errorf("%w: project %q not found in config", ErrInvalidQuery, query.ProjectFilter())
		}
		projects, drafts = projects[index:index+1], drafts[index:index+1]
	}

	view := buildView(declaration.TenantID, declaration.Name, declared, server, projects, drafts)
	view.ArchPolicyError = archPolicyError
	if missingArchPolicy {
		view.ArchPolicyError = missingPolicyReason(projects)
	}
	return Result{ConfigPath: declaration.ConfigPath, View: view, Declared: projects}, nil
}

func indexByName(projects []declaredproject.Project, name string) int {
	for index, project := range projects {
		if project.Name() == name {
			return index
		}
	}
	return -1
}

func missingPolicyReason(projects []declaredproject.Project) string {
	var names, tools []string
	for _, project := range projects {
		needing := project.Plan().ToolsNeedingArchitectureFile()
		if len(needing) == 0 {
			continue
		}
		names = append(names, strconv.Quote(project.Name()))
		for _, tool := range needing {
			if !slices.Contains(tools, tool) {
				tools = append(tools, tool)
			}
		}
	}
	slices.Sort(tools)
	selected := strings.Join(tools, " and ")
	switch len(names) {
	case 0:
		return ""
	case 1:
		return "it does not exist, and project " + names[0] + " selects " + selected + ": write it, or take " + selected + " out of its tooling"
	default:
		return "it does not exist, and projects " + strings.Join(names, ", ") + " select " + selected + ": write it, or take " + selected + " out of their tooling"
	}
}
