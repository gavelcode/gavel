package ingestevidence

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type CoveredFile struct {
	Path  casefilevo.SourcePath
	Lines coverage.FileLines
}

type Command struct {
	tenantID     tenant.TenantID
	caseFileID   casefilevo.CaseFileID
	evidences    []evidencedto.Evidence
	coveredFiles [][]CoveredFile
}

func NewCommand(rawTenantID, rawCaseFileID string, evidences []evidencedto.Evidence) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(rawCaseFileID) == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	caseFileID, err := casefilevo.ParseCaseFileID(rawCaseFileID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: case file id: %w", ErrInvalidCommand, err)
	}
	if len(evidences) == 0 {
		return Command{}, fmt.Errorf("%w: at least one evidence is required", ErrInvalidCommand)
	}
	coveredFiles := make([][]CoveredFile, len(evidences))
	for index, received := range evidences {
		files, err := coveredFilesOf(received)
		if err != nil {
			return Command{}, fmt.Errorf("%w: evidence[%d]: %w", ErrInvalidCommand, index, err)
		}
		coveredFiles[index] = files
	}
	copied := make([]evidencedto.Evidence, len(evidences))
	copy(copied, evidences)
	return Command{tenantID: tenantID, caseFileID: caseFileID, evidences: copied, coveredFiles: coveredFiles}, nil
}

func coveredFilesOf(received evidencedto.Evidence) ([]CoveredFile, error) {
	if received.Coverage == nil {
		return nil, nil
	}
	byPath := make(map[string]CoveredFile, len(received.Coverage.ByFile))
	for _, entry := range received.Coverage.ByFile {
		path, err := casefilevo.NewSourcePath(entry.FilePath)
		if err != nil {
			return nil, fmt.Errorf("coverage of file %q: %w", entry.FilePath, err)
		}
		lines, err := coverage.NewFileLines(entry.Covered, entry.Uncovered)
		if err != nil {
			return nil, fmt.Errorf("coverage of file %q: %w", entry.FilePath, err)
		}
		if held, repeated := byPath[path.String()]; repeated {
			lines = held.Lines.Merge(lines)
		}
		byPath[path.String()] = CoveredFile{Path: path, Lines: lines}
	}
	files := slices.SortedFunc(maps.Values(byPath), func(first, second CoveredFile) int {
		return strings.Compare(first.Path.String(), second.Path.String())
	})
	return files, nil
}

func (c Command) TenantID() tenant.TenantID         { return c.tenantID }
func (c Command) CaseFileID() casefilevo.CaseFileID { return c.caseFileID }

func (c Command) Evidences() []evidencedto.Evidence {
	copied := make([]evidencedto.Evidence, len(c.evidences))
	copy(copied, c.evidences)
	return copied
}

func (c Command) coveredFilesOfEvidence(index int) []CoveredFile {
	return c.coveredFiles[index]
}
