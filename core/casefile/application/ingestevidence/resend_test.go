package ingestevidence_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

func TestTheEvidenceAndItsFilesAreSavedInsideOneUnitOfWork(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	sent := newCoverage(evidencedto.FileCoverage{FilePath: "main.go", Covered: []int{1, 2}, Uncovered: []int{3}})
	sent.ID = uuid.NewString()
	command, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{sent})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), command)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), command)
	require.NoError(t, err)

	assert.Equal(t, 2, store.within)
	require.Len(t, store.saved, 1, "the files of an evidence that is already held are not written again")
	require.Len(t, loadCaseFile(t, caseFiles, cfID).Evidences(), 1)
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
}
