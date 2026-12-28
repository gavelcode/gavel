package sendtoserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

type Handler struct {
	server  Server
	sources SourceReader
	log     *slog.Logger
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func NewHandler(server Server, sources SourceReader, opts ...HandlerOption) *Handler {
	if server == nil {
		panic("sendtoserver: server must not be nil")
	}
	if sources == nil {
		panic("sendtoserver: source reader must not be nil")
	}
	handler := &Handler{
		server:  server,
		sources: sources,
		log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	project, adopted, err := h.prepareProject(ctx, cmd)
	if err != nil {
		return Result{}, err
	}

	caseFileID, err := h.server.OpenCaseFile(ctx, project.ID, cmd.CommitSHA(), cmd.Branch(), cmd.StartedAt(), cmd.Absolute(), cmd.Scope())
	if err != nil {
		return Result{}, fmt.Errorf("open case file: %w", err)
	}
	for _, evidence := range cmd.Evidences() {
		if err := h.server.IngestEvidence(ctx, caseFileID, evidence); err != nil {
			return Result{}, fmt.Errorf("ingest %s evidence: %w", evidence.Subtype, err)
		}
	}
	h.uploadSources(ctx, cmd, caseFileID)
	judgement, err := h.server.Finalize(ctx, caseFileID, cmd.Report())
	if err != nil {
		return Result{}, fmt.Errorf("finalize case file: %w", err)
	}

	result := h.filePleading(ctx, cmd, project)
	result.Judgement = judgement
	result.GateAdopted = adopted
	if wanted := cmd.DefaultBranch(); wanted != "" && project.DefaultBranch != wanted {
		result.ServerDefaultBranch = project.DefaultBranch
	}
	return result, nil
}

func (h *Handler) prepareProject(ctx context.Context, cmd Command) (ProjectInfo, bool, error) {
	project, err := h.server.FindProject(ctx, cmd.Project())
	switch {
	case errors.Is(err, ErrProjectNotFound):
		project, err = h.createProject(ctx, cmd)
		if err != nil {
			return ProjectInfo{}, false, err
		}
	case err != nil:
		return ProjectInfo{}, false, fmt.Errorf("fetch project: %w", err)
	}
	if project.HasGate || len(cmd.Gate().Rules) == 0 {
		return project, false, nil
	}
	err = h.server.AdoptGate(ctx, cmd.Project(), cmd.Gate())
	if errors.Is(err, ErrGateAlreadySet) {
		return project, false, nil
	}
	if errors.Is(err, ErrForbidden) {
		return ProjectInfo{}, false, fmt.Errorf("the project %s has no quality gate on the server and the token may not set it: use an administrator's token with the project_sync scope, or ask an administrator to set it (%w)", cmd.Project(), err)
	}
	if err != nil {
		return ProjectInfo{}, false, fmt.Errorf("set quality gate: %w", err)
	}
	return project, true, nil
}

func (h *Handler) createProject(ctx context.Context, cmd Command) (ProjectInfo, error) {
	h.log.InfoContext(ctx, "project not found on server, creating", "project", cmd.Project())
	project, err := h.server.CreateProject(ctx, cmd.Project(), cmd.ProjectName(), cmd.TargetPattern(), cmd.DefaultBranch())
	if errors.Is(err, ErrProjectAlreadyExists) {
		project, err = h.server.FindProject(ctx, cmd.Project())
		if err != nil {
			return ProjectInfo{}, fmt.Errorf("fetch project: %w", err)
		}
		return project, nil
	}
	if errors.Is(err, ErrForbidden) {
		return ProjectInfo{}, fmt.Errorf("the token may not create the project %s on the server: use an administrator's token with the project_sync scope, or ask an administrator to create it (%w)", cmd.Project(), err)
	}
	if err != nil {
		return ProjectInfo{}, fmt.Errorf("create project: %w", err)
	}
	return project, nil
}

func (h *Handler) uploadSources(ctx context.Context, cmd Command, caseFileID string) {
	workspace := cmd.Workspace()
	findings := cmd.Findings()
	if workspace == "" || len(findings) == 0 {
		return
	}
	seen := make(map[string]struct{})
	var files []SourceFile
	for _, finding := range findings {
		if finding.FilePath == "" {
			continue
		}
		path, err := casefilevo.NewSourcePath(finding.FilePath)
		if err != nil {
			h.log.WarnContext(ctx, "source left out: the server would refuse its path", "file", finding.FilePath, "error", err)
			continue
		}
		if _, ok := seen[path.String()]; ok {
			continue
		}
		seen[path.String()] = struct{}{}
		content, err := h.sources.ReadSource(workspace, path.String())
		if err != nil {
			h.log.DebugContext(ctx, "skip source upload", "file", finding.FilePath, "error", err)
			continue
		}
		files = append(files, SourceFile{Path: path.String(), Content: string(content)})
	}
	upload, err := h.server.UploadSource(ctx, caseFileID, files)
	for _, path := range upload.LeftOut {
		h.log.WarnContext(ctx, "source left out: it does not fit in a request to the server", "file", path)
	}
	for _, failure := range upload.Failed {
		h.log.WarnContext(ctx, "source upload failed", "files", failure.Files, "error", failure.Err)
	}
	if err != nil {
		h.log.WarnContext(ctx, "source upload failed", "files", len(files), "error", err)
	}
}

func (h *Handler) filePleading(ctx context.Context, cmd Command, project ProjectInfo) Result {
	pleading, ok := cmd.Pleading()
	if !ok {
		return Result{}
	}
	err := h.server.FilePleading(ctx, PleadingFiling{
		Project:      cmd.Project(),
		Number:       pleading.Number,
		Title:        pleading.Title,
		Petitioner:   pleading.Petitioner,
		SourceBranch: pleading.SourceBranch,
		TargetBranch: targetBranchOf(pleading, cmd, project),
		CommitSHA:    cmd.CommitSHA(),
		RunBranch:    cmd.Branch(),
	})
	return Result{PleadingFailure: err}
}

func targetBranchOf(pleading Pleading, cmd Command, project ProjectInfo) string {
	if pleading.TargetBranch != "" {
		return pleading.TargetBranch
	}
	if project.DefaultBranch != "" {
		return project.DefaultBranch
	}
	return cmd.DefaultBranch()
}
