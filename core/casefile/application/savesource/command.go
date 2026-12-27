package savesource

import (
	"fmt"
	"sort"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const MaxFiles = 500

type File struct {
	Path    string
	Content string
}

type SourceFile struct {
	Path    casefilevo.SourcePath
	Content string
}

type Command struct {
	tenantID   tenant.TenantID
	caseFileID casefilevo.CaseFileID
	files      []SourceFile
}

func NewCommand(rawTenantID, rawCaseFileID string, files []File) (Command, error) {
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	caseFileID, err := casefilevo.ParseCaseFileID(rawCaseFileID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: case file id: %w", ErrInvalidCommand, err)
	}
	if len(files) == 0 {
		return Command{}, fmt.Errorf("%w: at least one file is required", ErrInvalidCommand)
	}
	if len(files) > MaxFiles {
		return Command{}, fmt.Errorf("%w: %d files were sent and at most %d are accepted at once", ErrInvalidCommand, len(files), MaxFiles)
	}
	byPath := make(map[string]SourceFile, len(files))
	for _, file := range files {
		path, err := casefilevo.NewSourcePath(file.Path)
		if err != nil {
			return Command{}, fmt.Errorf("%w: file %q: %w", ErrInvalidCommand, file.Path, err)
		}
		byPath[path.String()] = SourceFile{Path: path, Content: file.Content}
	}
	kept := make([]SourceFile, 0, len(byPath))
	for _, file := range byPath {
		kept = append(kept, file)
	}
	sort.Slice(kept, func(first, second int) bool { return kept[first].Path.String() < kept[second].Path.String() })
	return Command{tenantID: tenantID, caseFileID: caseFileID, files: kept}, nil
}

func (c Command) TenantID() tenant.TenantID         { return c.tenantID }
func (c Command) CaseFileID() casefilevo.CaseFileID { return c.caseFileID }
func (c Command) Files() []SourceFile               { return append([]SourceFile(nil), c.files...) }
