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

type SourceBatchFailure struct {
	Files int
	Err   error
}

type SourceUpload struct {
	LeftOut []string
	Failed  []SourceBatchFailure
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
	UploadSource(ctx context.Context, caseFileID string, files []SourceFile) (SourceUpload, error)
	FilePleading(ctx context.Context, filing PleadingFiling) error
}

type SourceReader interface {
	ReadSource(workspace, path string) ([]byte, error)
}
