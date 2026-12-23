package sendtoserver

import (
	"context"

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
}

type Server interface {
	FindProject(ctx context.Context, key string) (string, error)
	CreateProject(ctx context.Context, key, name, targetPattern string) (string, error)
	OpenCaseFile(ctx context.Context, projectID, commitSHA, branch string) (string, error)
	IngestEvidence(ctx context.Context, caseFileID string, evidence evidencedto.Evidence) error
	Finalize(ctx context.Context, caseFileID string, verdict Verdict, counters Counters) error
	UploadSource(ctx context.Context, projectKey, commitSHA string, files []SourceFile) error
	FilePleading(ctx context.Context, filing PleadingFiling) error
}

type SourceReader interface {
	ReadSource(workspace, path string) ([]byte, error)
}
