package ingestevidence_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenantExternal = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

var testTime = time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC)

func TestExecuteAppendsEvidencesAndPersists(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	projects := projectmemory.NewProjectRepository()
	cfID := seedCaseFile(t, caseFiles, projects)

	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newFindings(t)})
	require.NoError(t, err)

	res, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	require.Len(t, res.EvidenceIDs, 1)
	assert.NotEmpty(t, res.Events)
}

func TestExecuteCaseFileNotFound(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()

	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	cmd, _ := ingestevidence.NewCommand(testTenantExternal.String(), uuid.NewString(), []evidencedto.Evidence{newFindings(t)})

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load case file")
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := ingestevidence.NewCommand(testTenantExternal.String(), "", []evidencedto.Evidence{newFindings(t)})
	require.ErrorIs(t, err, ingestevidence.ErrInvalidCommand)

	_, err = ingestevidence.NewCommand(testTenantExternal.String(), uuid.NewString(), nil)
	require.ErrorIs(t, err, ingestevidence.ErrInvalidCommand)
}

func seedCaseFile(t *testing.T, caseFiles *casefilememory.CaseFileRepository, projects *projectmemory.ProjectRepository) string {
	t.Helper()
	project, err := aggregates.NewProject(testTenantExternal, projecttest.Key(t, "p-"+uuid.NewString()), projecttest.Name(t, "P"), projecttest.TargetPattern(t, "//..."), projecttest.Moment)
	require.NoError(t, err)
	project.ClearEvents()
	require.NoError(t, projects.Save(context.Background(), project))

	h := createcasefile.NewHandler(caseFiles, judgingPolicies(projects), casefilememory.LocalRegistry{})
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), project.ID().String(), "abc123", "main", testTime)
	require.NoError(t, err)
	res, err := h.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return res.CaseFileID
}

func newFindings(t *testing.T) evidencedto.Evidence {
	t.Helper()
	return evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "golangci-lint",
		CollectedAt: testTime,
		Findings: []evidencedto.Finding{
			{
				Tool:          "golangci-lint",
				RuleID:        "errcheck",
				Severity:      "error",
				FilePath:      "main.go",
				Line:          1,
				Message:       "ignored error",
				FingerprintID: uuid.NewString(),
			},
		},
	}
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projects))
}

type conflictingCaseFiles struct {
	*casefilememory.CaseFileRepository
	conflicts int
	saves     int
}

func (r *conflictingCaseFiles) Save(ctx context.Context, caseFile casefileagg.CaseFile) error {
	r.saves++
	if r.conflicts > 0 {
		r.conflicts--
		return casefileagg.ErrConcurrentUpdate
	}
	if err := r.CaseFileRepository.Save(ctx, caseFile); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func TestExecuteRetriesWhenTheCaseFileWasChangedConcurrently(t *testing.T) {
	caseFiles := &conflictingCaseFiles{CaseFileRepository: casefilememory.NewCaseFileRepository(), conflicts: 2}
	projects := projectmemory.NewProjectRepository()
	cfID := seedCaseFile(t, caseFiles.CaseFileRepository, projects)
	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newFindings(t)})
	require.NoError(t, err)

	res, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 3, caseFiles.saves)
	stored := loadCaseFile(t, caseFiles.CaseFileRepository, cfID)
	require.Len(t, stored.Evidences(), 1)
	assert.Equal(t, []string{stored.Evidences()[0].ID().String()}, res.EvidenceIDs, "the ids reported are the ones stored")
}

func TestExecuteGivesUpWhenConflictsDoNotStop(t *testing.T) {
	caseFiles := &conflictingCaseFiles{CaseFileRepository: casefilememory.NewCaseFileRepository(), conflicts: 1000}
	projects := projectmemory.NewProjectRepository()
	cfID := seedCaseFile(t, caseFiles.CaseFileRepository, projects)
	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newFindings(t)})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
	assert.Equal(t, 20, caseFiles.saves)
}

func TestExecuteStopsRetryingWhenTheRequestIsCancelled(t *testing.T) {
	caseFiles := &conflictingCaseFiles{CaseFileRepository: casefilememory.NewCaseFileRepository(), conflicts: 1000}
	projects := projectmemory.NewProjectRepository()
	cfID := seedCaseFile(t, caseFiles.CaseFileRepository, projects)
	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newFindings(t)})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = handler.Execute(ctx, cmd)

	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, caseFiles.saves, 20)
}

func TestExecuteKeepsEveryEvidenceOfSimultaneousUploads(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	projects := projectmemory.NewProjectRepository()
	cfID := seedCaseFile(t, caseFiles, projects)
	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})

	var uploads sync.WaitGroup
	errs := make([]error, 2)
	for index := range errs {
		cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newFindings(t)})
		require.NoError(t, err)
		uploads.Add(1)
		go func() {
			defer uploads.Done()
			_, errs[index] = handler.Execute(context.Background(), cmd)
		}()
	}
	uploads.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Len(t, loadCaseFile(t, caseFiles, cfID).Evidences(), 2)
}

func TestExecuteWithAnEvidenceIdItAlreadyHoldsChangesNothing(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	projects := projectmemory.NewProjectRepository()
	cfID := seedCaseFile(t, caseFiles, projects)
	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	evidenceDTO := newFindings(t)
	evidenceDTO.ID = uuid.NewString()
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{evidenceDTO})
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	res, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{evidenceDTO.ID}, res.EvidenceIDs)
	assert.Empty(t, res.Events)
	assert.Len(t, loadCaseFile(t, caseFiles, cfID).Evidences(), 1)
}

func TestExecuteRejectsAnEvidenceIdOfAnotherCaseFile(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	projects := projectmemory.NewProjectRepository()
	first := seedCaseFile(t, caseFiles, projects)
	second := seedCaseFile(t, caseFiles, projects)
	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	evidenceDTO := newFindings(t)
	evidenceDTO.ID = uuid.NewString()
	firstCmd, err := ingestevidence.NewCommand(testTenantExternal.String(), first, []evidencedto.Evidence{evidenceDTO})
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), firstCmd)
	require.NoError(t, err)
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), second, []evidencedto.Evidence{evidenceDTO})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	assert.ErrorIs(t, err, casefileagg.ErrEvidenceTaken)
}

func loadCaseFile(t *testing.T, caseFiles *casefilememory.CaseFileRepository, id string) *casefileagg.CaseFile {
	t.Helper()
	parsed, err := casefilevo.ParseCaseFileID(id)
	require.NoError(t, err)
	found, err := caseFiles.FindByID(context.Background(), testTenantExternal, parsed)
	require.NoError(t, err)
	return &found
}

type fakeFileCoverage struct {
	saved   []savedFileCoverage
	missing []savedFileCoverage
	err     error
}

type savedFileCoverage struct {
	caseFileID casefilevo.CaseFileID
	entries    []ingestevidence.CoveredFile
}

func (f *fakeFileCoverage) Save(_ context.Context, caseFileID casefilevo.CaseFileID, entries []ingestevidence.CoveredFile) error {
	f.saved = append(f.saved, savedFileCoverage{caseFileID: caseFileID, entries: entries})
	return f.err
}

func (f *fakeFileCoverage) SaveMissing(_ context.Context, caseFileID casefilevo.CaseFileID, entries []ingestevidence.CoveredFile) error {
	f.missing = append(f.missing, savedFileCoverage{caseFileID: caseFileID, entries: entries})
	return f.err
}

func newCoverage(byFile ...evidencedto.FileCoverage) evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "lcov",
		CollectedAt: testTime,
		Coverage:    &evidencedto.Coverage{TotalLines: 100, CoveredLines: 80, ByFile: byFile},
	}
}

func TestExecuteSavesTheFileCoverageOfTheEvidence(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	entry := evidencedto.FileCoverage{FilePath: "main.go", Covered: []int{1, 2}, Uncovered: []int{3}}
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newCoverage(entry)})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, store.saved, 1)
	assert.Equal(t, cfID, store.saved[0].caseFileID.String())
	assert.Equal(t, []ingestevidence.CoveredFile{{Path: sourcePath(t, "main.go"), Lines: linesOf(t, []int{1, 2}, []int{3})}}, store.saved[0].entries)
}

func linesOf(t *testing.T, covered, uncovered []int) coverage.FileLines {
	t.Helper()
	lines, err := coverage.NewFileLines(covered, uncovered)
	require.NoError(t, err)
	return lines
}

func TestNewCommandRefusesALineBelowOne(t *testing.T) {
	_, err := ingestevidence.NewCommand(testTenantExternal.String(), uuid.NewString(), []evidencedto.Evidence{
		newCoverage(evidencedto.FileCoverage{FilePath: "a.go", Covered: []int{0}}),
	})

	require.ErrorIs(t, err, ingestevidence.ErrInvalidCommand)
	assert.ErrorIs(t, err, coverage.ErrInvalidFileLines)
}

func TestExecuteGivesTheStoreEachPathOnceWithTheLinesOfAllItsEntries(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	var entries []evidencedto.FileCoverage
	for line := 1; line <= 50; line++ {
		entries = append(entries, evidencedto.FileCoverage{FilePath: "./a.go", Covered: []int{line}, Uncovered: []int{100}})
	}
	entries = append(entries, evidencedto.FileCoverage{FilePath: "b.go", Covered: []int{1}}, evidencedto.FileCoverage{FilePath: "a.go", Uncovered: []int{51}})
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newCoverage(entries...)})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, store.saved, 1)
	require.Len(t, store.saved[0].entries, 2)
	first := store.saved[0].entries[0]
	assert.Equal(t, "a.go", first.Path.String())
	assert.Len(t, first.Lines.Covered(), 50)
	assert.Equal(t, []int{51, 100}, first.Lines.Uncovered())
	assert.Equal(t, "b.go", store.saved[0].entries[1].Path.String())
}

func sourcePath(t *testing.T, raw string) casefilevo.SourcePath {
	t.Helper()
	path, err := casefilevo.NewSourcePath(raw)
	require.NoError(t, err)
	return path
}

func TestExecuteSavesTheFileCoverageUnderTheCleanPathOfTheFile(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{
		newCoverage(evidencedto.FileCoverage{FilePath: "./src/../a.go", Covered: []int{1}}),
	})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, store.saved, 1)
	assert.Equal(t, "a.go", store.saved[0].entries[0].Path.String())
}

func TestNewCommandRefusesTheCoverageOfAFileThatIsNotInTheRepository(t *testing.T) {
	for name, path := range map[string]string{"empty": "", "outside": "../a.go", "absolute": "/etc/a.go"} {
		t.Run(name, func(t *testing.T) {
			_, err := ingestevidence.NewCommand(testTenantExternal.String(), uuid.NewString(), []evidencedto.Evidence{
				newCoverage(evidencedto.FileCoverage{FilePath: path, Covered: []int{1}}),
			})

			require.ErrorIs(t, err, ingestevidence.ErrInvalidCommand)
			require.ErrorIs(t, err, casefilevo.ErrInvalidSourcePath)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestExecuteSavesNoFileCoverageWithoutEntries(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newFindings(t), newCoverage()})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, store.saved)
}

func TestExecuteWithoutAFileCoverageStoreIgnoresTheEntries(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	handler := ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{})
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newCoverage(evidencedto.FileCoverage{FilePath: "main.go"})})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
}

func TestExecuteSavesTheFileCoverageOnlyAfterTheEvidenceIsStored(t *testing.T) {
	caseFiles := &conflictingCaseFiles{CaseFileRepository: casefilememory.NewCaseFileRepository(), conflicts: 1000}
	cfID := seedCaseFile(t, caseFiles.CaseFileRepository, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{}
	handler := ingestevidence.NewHandler(caseFiles, store)
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newCoverage(evidencedto.FileCoverage{FilePath: "main.go"})})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
	assert.Empty(t, store.saved)
}

func TestExecuteReturnsAFailureToSaveTheFileCoverage(t *testing.T) {
	caseFiles := casefilememory.NewCaseFileRepository()
	cfID := seedCaseFile(t, caseFiles, projectmemory.NewProjectRepository())
	store := &fakeFileCoverage{err: errors.New("disk full")}
	handler := ingestevidence.NewHandler(caseFiles, store)
	cmd, err := ingestevidence.NewCommand(testTenantExternal.String(), cfID, []evidencedto.Evidence{newCoverage(evidencedto.FileCoverage{FilePath: "main.go"})})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, store.err)
	assert.Contains(t, err.Error(), "save file coverage")
}
