package sendtoserver

import (
	"context"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

type SourceFile struct {
	Path    string
	Content string
}

type PleadingFiling struct {
	Project      string
	Number       int
	Title        string
	Petitioner   string
	SourceBranch string
	TargetBranch string
	CommitSHA    string
	RunBranch    string
}

type ProjectInfo struct {
	ID            string
	DefaultBranch string
	HasGate       bool
}

type RunScope struct {
	Pattern  string
	Excludes []string
}

type Server interface {
	FindProject(ctx context.Context, key string) (ProjectInfo, error)
	CreateProject(ctx context.Context, key, name, targetPattern, defaultBranch string) (ProjectInfo, error)
	AdoptGate(ctx context.Context, projectKey string, gate Gate) error
	OpenCaseFile(ctx context.Context, projectID, commitSHA, branch string, startedAt time.Time, fresh bool, scope *RunScope) (string, error)
	IngestEvidence(ctx context.Context, caseFileID string, evidence evidencedto.Evidence) error
	Finalize(ctx context.Context, caseFileID string, report Report) (Judgement, error)
	UploadSource(ctx context.Context, projectKey, commitSHA string, files []SourceFile) error
	FilePleading(ctx context.Context, filing PleadingFiling) error
}

type SourceReader interface {
	ReadSource(workspace, path string) ([]byte, error)
}
