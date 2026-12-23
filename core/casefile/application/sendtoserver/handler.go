package sendtoserver

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
)

const (
	defaultTargetPattern = "//..."
	formatSARIF          = "sarif"
	formatLCOV           = "lcov"
	formatSource         = "source"
	subtypeCodeQuality   = "code_quality"
	lcovSource           = "coverage.lcov"
	emptySARIFSuffix     = ".empty.sarif"
	emptySARIF           = `{"$schema":"https://json.schemastore.org/sarif-2.1.0.json","version":"2.1.0","runs":[{"tool":{"driver":{"name":"gavel","informationUri":"https://gavel.dev","rules":[]}},"results":[]}]}`
)

type Handler struct {
	server   Server
	findings *parsefind.Handler
	coverage *parsecov.Handler
	sources  SourceReader
	log      *slog.Logger
	now      func() time.Time
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func WithClock(now func() time.Time) HandlerOption {
	return func(h *Handler) { h.now = now }
}

func NewHandler(server Server, findings *parsefind.Handler, coverage *parsecov.Handler, sources SourceReader, opts ...HandlerOption) *Handler {
	if server == nil {
		panic("sendtoserver: server must not be nil")
	}
	if findings == nil {
		panic("sendtoserver: findings parser must not be nil")
	}
	if coverage == nil {
		panic("sendtoserver: coverage parser must not be nil")
	}
	if sources == nil {
		panic("sendtoserver: source reader must not be nil")
	}
	handler := &Handler{
		server:   server,
		findings: findings,
		coverage: coverage,
		sources:  sources,
		log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		now:      time.Now,
	}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	submitErr := h.submit(ctx, cmd)
	if submitErr != nil && !cmd.PleadingAfterFailure() {
		return Result{}, submitErr
	}
	return h.filePleading(ctx, cmd), submitErr
}

func (h *Handler) submit(ctx context.Context, cmd Command) error {
	projectID, err := h.server.FindProject(ctx, cmd.Project())
	if err != nil {
		h.log.InfoContext(ctx, "project not found on server, creating", "project", cmd.Project())
		projectID, err = h.server.CreateProject(ctx, cmd.Project(), cmd.Project(), targetPatternOf(cmd))
		if err != nil {
			return fmt.Errorf("fetch project: %w", err)
		}
	}

	caseFileID, err := h.server.OpenCaseFile(ctx, projectID, cmd.CommitSHA(), cmd.Branch())
	if err != nil {
		return fmt.Errorf("open case file: %w", err)
	}

	if err := h.ingest(ctx, caseFileID, cmd); err != nil {
		return err
	}

	verdict := cmd.Verdict()
	verdict.EvaluatedAt = h.now().UTC()
	if err := h.server.Finalize(ctx, caseFileID, verdict, cmd.Counters()); err != nil {
		return fmt.Errorf("finalize case file: %w", err)
	}

	h.uploadSources(ctx, cmd)
	return nil
}

func targetPatternOf(cmd Command) string {
	if cmd.TargetPattern() == "" {
		return defaultTargetPattern
	}
	return cmd.TargetPattern()
}

func (h *Handler) ingest(ctx context.Context, caseFileID string, cmd Command) error {
	for _, file := range evidenceFiles(cmd) {
		evidence, err := h.parse(ctx, file)
		if err != nil {
			return fmt.Errorf("parse %s evidence %q: %w", file.Format, file.Source, err)
		}
		if evidence == nil {
			continue
		}
		if err := h.server.IngestEvidence(ctx, caseFileID, *evidence); err != nil {
			return fmt.Errorf("ingest %s evidence: %w", file.Format, err)
		}
	}

	if architecture := cmd.Evidence().Architecture; architecture != nil {
		if err := h.server.IngestEvidence(ctx, caseFileID, *architecture); err != nil {
			return fmt.Errorf("ingest architecture evidence: %w", err)
		}
	}
	return nil
}

func evidenceFiles(cmd Command) []RawEvidence {
	collected := cmd.Evidence()
	files := append([]RawEvidence(nil), collected.SARIF...)
	if collected.LCOV != nil {
		files = append(files, RawEvidence{Format: formatLCOV, Source: lcovSource, Data: collected.LCOV})
	}
	if len(files) == 0 {
		files = append(files, RawEvidence{Format: formatSARIF, Source: cmd.Project() + emptySARIFSuffix, Data: []byte(emptySARIF)})
	}
	return files
}

func (h *Handler) parse(ctx context.Context, file RawEvidence) (*evidencedto.Evidence, error) {
	switch file.Format {
	case formatSARIF:
		query, err := parsefind.NewQuery(file.Data, formatSARIF, file.Source, subtypeCodeQuality)
		if err != nil {
			return nil, fmt.Errorf("findings query: %w", err)
		}
		query, err = query.WithProvenanceName(file.Provenance)
		if err != nil {
			return nil, fmt.Errorf("findings provenance: %w", err)
		}
		result, err := h.findings.Execute(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("parse findings: %w", err)
		}
		return &result.Evidence, nil
	case formatLCOV:
		query, err := parsecov.NewQuery(file.Data, formatLCOV, file.Source)
		if err != nil {
			return nil, fmt.Errorf("coverage query: %w", err)
		}
		result, err := h.coverage.Execute(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("parse coverage: %w", err)
		}
		return &result.Evidence, nil
	case formatSource:
		return nil, nil
	}
	return nil, fmt.Errorf("unknown evidence format %q", file.Format)
}

func (h *Handler) uploadSources(ctx context.Context, cmd Command) {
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
		if _, ok := seen[finding.FilePath]; ok {
			continue
		}
		seen[finding.FilePath] = struct{}{}
		content, err := h.sources.ReadSource(workspace, finding.FilePath)
		if err != nil {
			h.log.DebugContext(ctx, "skip source upload", "file", finding.FilePath, "error", err)
			continue
		}
		files = append(files, SourceFile{Path: finding.FilePath, Content: string(content)})
	}
	if len(files) == 0 {
		return
	}
	if err := h.server.UploadSource(ctx, cmd.Project(), cmd.CommitSHA(), files); err != nil {
		h.log.WarnContext(ctx, "source upload failed", "error", err)
	}
}

func (h *Handler) filePleading(ctx context.Context, cmd Command) Result {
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
		TargetBranch: cmd.Branch(),
		CommitSHA:    cmd.CommitSHA(),
	})
	return Result{PleadingFailure: err}
}
