package savesource

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
)

type File struct {
	Path    string
	Content string
}

type SourceFile struct {
	Path    sourcefile.Path
	Content []byte
}

type Command struct {
	tenantID   tenant.TenantID
	projectKey string
	commit     string
	files      []SourceFile
}

func NewCommand(tenantID, projectKey, commit string, files []File) (Command, error) {
	trimmed := strings.TrimSpace(commit)
	if trimmed == "" {
		return Command{}, fmt.Errorf("%w: %w", ErrInvalidCommand, ErrCommitRequired)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(projectKey) == "" {
		return Command{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidCommand)
	}
	safe := make([]SourceFile, 0, len(files))
	for _, file := range files {
		path, err := sourcefile.NewPath(strings.TrimSpace(file.Path))
		if err != nil {
			continue
		}
		safe = append(safe, SourceFile{Path: path, Content: []byte(file.Content)})
	}
	return Command{tenantID: tenantKey, projectKey: projectKey, commit: trimmed, files: safe}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }
func (c Command) ProjectKey() string        { return c.projectKey }
func (c Command) Commit() string            { return c.commit }
func (c Command) Files() []SourceFile       { return append([]SourceFile(nil), c.files...) }
