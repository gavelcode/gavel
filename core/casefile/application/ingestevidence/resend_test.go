package ingestevidence_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

func TestSendingTheSameIdAgainAfterTheFileCoverageFailedKeepsOneEvidenceAndItsFiles(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{err: errors.New("disk full")}
	handler := ingestevidence.NewHandler(caseFiles, store)
	entry := evidencedto.FileCoverage{FilePath: "main.go", Covered: []int{1, 2}, Uncovered: []int{3}}
	sent := newCoverage(entry)
	sent.ID = uuid.NewString()
	command, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{sent})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), command)
	require.Error(t, err)
	store.err = nil
	again, err := handler.Execute(context.Background(), command)
	require.NoError(t, err)

	stored := loadCaseFile(t, caseFiles, cfID)
	require.Len(t, stored.Evidences(), 1)
	assert.Equal(t, []string{sent.ID}, again.EvidenceIDs)
	require.Len(t, store.saved, 1)
	require.Len(t, store.missing, 1)
	assert.Equal(t, []ingestevidence.CoveredFile{{Path: sourcePath(t, "main.go"), Lines: coverage.NewFileLines([]int{1, 2}, []int{3})}}, store.missing[0].entries)
}

func TestSendingAnIdAgainWithOtherContentIsAConflictAndSavesNeitherTheEvidenceNorItsFiles(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	first := newCoverage(evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{1}})
	first.ID = uuid.NewString()
	second := newCoverage(evidencedto.FileCoverage{FilePath: "b.go", Covered: []int{1, 2}})
	second.ID = first.ID
	second.Coverage.TotalLines = 200
	firstCommand, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{first})
	require.NoError(t, err)
	secondCommand, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{second})
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), firstCommand)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), secondCommand)

	require.ErrorIs(t, err, casefileagg.ErrEvidenceDiffers)
	assert.Contains(t, err.Error(), first.ID)
	require.Len(t, store.saved, 1)
	assert.Equal(t, "a.go", store.saved[0].entries[0].Path.String())
	stored := loadCaseFile(t, caseFiles, cfID)
	require.Len(t, stored.Evidences(), 1)
}

func TestAnIdRepeatedInOneRequestWithOtherContentIsAConflictAndStoresNothing(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	first := newCoverage(evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{1}})
	first.ID = uuid.NewString()
	second := newCoverage(evidencedto.FileCoverage{FilePath: "b.go", Covered: []int{1}})
	second.ID = first.ID
	second.Coverage.CoveredLines = 10
	command, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{first, second})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), command)

	require.ErrorIs(t, err, casefileagg.ErrEvidenceDiffers)
	assert.Empty(t, store.saved)
	assert.Empty(t, loadCaseFile(t, caseFiles, cfID).Evidences())
}

func TestAnIdRepeatedInOneRequestWithTheSameContentStoresOneEvidence(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	sent := newFindings(t)
	sent.ID = uuid.NewString()
	command, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{sent, sent})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), command)

	require.NoError(t, err)
	assert.Len(t, loadCaseFile(t, caseFiles, cfID).Evidences(), 1)
}

func TestSendingAHeldIdAgainWithTheSameTotalsAndOtherLinesDoesNotReplaceTheStoredLines(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	first := newCoverage(evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{1}})
	first.ID = uuid.NewString()
	other := newCoverage(evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{2}, Uncovered: []int{1}})
	other.ID = first.ID
	firstCommand, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{first})
	require.NoError(t, err)
	otherCommand, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{other})
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), firstCommand)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), otherCommand)

	require.NoError(t, err)
	require.Len(t, store.saved, 1)
	assert.Equal(t, []int{1}, store.saved[0].entries[0].Lines.Covered())
	require.Len(t, store.missing, 1)
	assert.Equal(t, []int{2}, store.missing[0].entries[0].Lines.Covered())
}

func TestANewEvidenceIdIsSavedAsWellAndTheStoreMergesItsLines(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	first := newCoverage(evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{1}})
	first.ID = uuid.NewString()
	second := newCoverage(evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{2}})
	second.ID = uuid.NewString()
	firstCommand, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{first})
	require.NoError(t, err)
	secondCommand, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{second})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), firstCommand)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), secondCommand)

	require.NoError(t, err)
	assert.Len(t, store.saved, 2)
	assert.Empty(t, store.missing)
}
