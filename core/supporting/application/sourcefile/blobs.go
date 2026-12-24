package sourcefile

import "context"

type Blobs interface {
	Fetch(ctx context.Context, projectID, commitSHA, filePath string) ([]byte, string, error)
	Save(ctx context.Context, projectID, commitSHA, filePath string, content []byte, contentType string) error
}
