package verdictfile_test

import (
	"context"
	encjson "encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/infrastructure/verdictfile"
)

var _ storedverdicts.Verdicts = verdictfile.Store{}

func TestSave_CreatesVerdictFile(t *testing.T) {
	workspace := t.TempDir()
	coverage := 85.0
	verdicts := []storedverdicts.Verdict{{
		Name: "core", Outcome: "pass", CommitSHA: "abc123", Branch: "main",
		StartedAt:       time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC),
		CoveragePercent: &coverage,
	}}

	err := verdictfile.Store{}.Save(context.Background(), workspace, verdicts)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(workspace, ".gavel", "results", "core", "verdict.json"))
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(data, &got))
	assert.Equal(t, "core", got["name"])
	assert.Equal(t, "pass", got["verdict"])
	assert.Equal(t, "abc123", got["commit_sha"])
	assert.Equal(t, "main", got["branch"])
	assert.Equal(t, "2025-06-20T10:00:00Z", got["started_at"])
	assert.Equal(t, 85.0, got["coverage_percent"])
}

func TestForget_RemovesTheStoredVerdictOfTheNamedProjectsOnly(t *testing.T) {
	workspace := t.TempDir()
	store := verdictfile.Store{}
	require.NoError(t, store.Save(context.Background(), workspace, []storedverdicts.Verdict{
		{Name: "core", Outcome: "pass"}, {Name: "web", Outcome: "fail"},
	}))

	require.NoError(t, store.Forget(context.Background(), workspace, []string{"core", "never-judged"}))

	loaded, err := store.Load(context.Background(), workspace)
	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	assert.Equal(t, "web", loaded.Verdicts[0].Name)
}

func TestForget_ALeftoverOfNoVerdictIsNotAnError(t *testing.T) {
	require.NoError(t, verdictfile.Store{}.Forget(context.Background(), t.TempDir(), []string{"core"}))
}

func TestLeave_MarksEachProjectInItsOwnFolderAndFinishTakesTheMarkAway(t *testing.T) {
	workspace := t.TempDir()
	store := verdictfile.Store{}
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	require.NoError(t, store.Leave(context.Background(), workspace, []storedverdicts.Unfinished{
		{Project: "core", StartedAt: started}, {Project: "team/app", StartedAt: started},
	}))

	assert.FileExists(t, filepath.Join(workspace, ".gavel", "results", "core", "unfinished"))
	assert.FileExists(t, filepath.Join(workspace, ".gavel", "results", "team", "app", "unfinished"))
	marked, err := store.Unfinished(context.Background(), workspace)
	require.NoError(t, err)
	assert.ElementsMatch(t, []storedverdicts.Unfinished{{Project: "core", StartedAt: started}, {Project: "team/app", StartedAt: started}}, marked)

	require.NoError(t, store.Finish(context.Background(), workspace, []storedverdicts.Unfinished{{Project: "core"}}))

	marked, err = store.Unfinished(context.Background(), workspace)
	require.NoError(t, err)
	assert.Equal(t, []storedverdicts.Unfinished{{Project: "team/app", StartedAt: started}}, marked)
}

func TestLeave_TheMarkOfARunThatDoesNotKnowItsProjectsKeepsWhetherItWasFull(t *testing.T) {
	workspace := t.TempDir()
	store := verdictfile.Store{}
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	require.NoError(t, store.Leave(context.Background(), workspace, []storedverdicts.Unfinished{
		{Full: true, StartedAt: started}, {Full: false, StartedAt: started},
	}))

	marked, err := store.Unfinished(context.Background(), workspace)
	require.NoError(t, err)
	assert.ElementsMatch(t, []storedverdicts.Unfinished{{Full: true, StartedAt: started}, {StartedAt: started}}, marked)

	require.NoError(t, store.Finish(context.Background(), workspace, []storedverdicts.Unfinished{{Full: false}}))
	marked, err = store.Unfinished(context.Background(), workspace)
	require.NoError(t, err)
	assert.Equal(t, []storedverdicts.Unfinished{{Full: true, StartedAt: started}}, marked)

	require.NoError(t, store.Finish(context.Background(), workspace, []storedverdicts.Unfinished{{Full: true}}))
	marked, err = store.Unfinished(context.Background(), workspace)
	require.NoError(t, err)
	assert.Empty(t, marked)
}

func TestUnfinished_WhereNothingWasMarkedIsEmptyAndFinishingNothingIsNotAnError(t *testing.T) {
	workspace := t.TempDir()
	marked, err := verdictfile.Store{}.Unfinished(context.Background(), workspace)
	require.NoError(t, err)
	assert.Empty(t, marked)
	require.NoError(t, verdictfile.Store{}.Finish(context.Background(), workspace, []storedverdicts.Unfinished{{Project: "core"}, {Full: true}}))
}

func TestAMarkDoesNotHideOrReplaceTheVerdictOfItsProject(t *testing.T) {
	workspace := t.TempDir()
	store := verdictfile.Store{}
	require.NoError(t, store.Save(context.Background(), workspace, []storedverdicts.Verdict{{Name: "core", Outcome: "pass"}}))

	require.NoError(t, store.Leave(context.Background(), workspace, []storedverdicts.Unfinished{{Project: "core"}}))

	loaded, err := store.Load(context.Background(), workspace)
	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	require.NoError(t, store.Forget(context.Background(), workspace, []string{"core"}))
	assert.FileExists(t, filepath.Join(workspace, ".gavel", "results", "core", "unfinished"))
}

func TestAMarkInAFolderThatIsALinkToOutsideIsRefused(t *testing.T) {
	workspace := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	require.NoError(t, os.MkdirAll(outside, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel", "results"), 0o755))
	link := filepath.Join(workspace, ".gavel", "results", "core")
	require.NoError(t, os.Symlink(outside, link))

	err := verdictfile.Store{}.Leave(context.Background(), workspace, []storedverdicts.Unfinished{{Project: "core"}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), link)
	assert.NoFileExists(t, filepath.Join(outside, "unfinished"))
}

func TestAMarkThatCannotBeWrittenSaysWhichOne(t *testing.T) {
	workspace := t.TempDir()
	results := filepath.Join(workspace, ".gavel", "results")
	require.NoError(t, os.MkdirAll(results, 0o755))
	require.NoError(t, os.Chmod(results, 0o555))
	t.Cleanup(func() { require.NoError(t, os.Chmod(results, 0o755)) })

	err := verdictfile.Store{}.Leave(context.Background(), workspace, []storedverdicts.Unfinished{{Project: "core"}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "core")
}

func TestSave_WritesOnlyWhatAReportNeeds(t *testing.T) {
	workspace := t.TempDir()
	verdicts := []storedverdicts.Verdict{{
		Name: "core", Outcome: "fail", CommitSHA: "abc123",
		Findings:   []storedverdicts.Finding{{Tool: "revive", RuleID: "r", Severity: "error", FilePath: "a.go", Line: 3, Message: "m", Fingerprint: "fp", Status: "new", Provenance: "catalog"}},
		Violations: []storedverdicts.Violation{{Rule: "deny", SourcePkg: "a", TargetPkg: "b", Message: "forbidden", Status: "existing"}},
		Delta:      &storedverdicts.Delta{HasPrevious: true, NewCount: 1, FixedCount: 2, ExistingCount: 3},
	}}

	require.NoError(t, verdictfile.Store{}.Save(context.Background(), workspace, verdicts))

	data, err := os.ReadFile(filepath.Join(workspace, ".gavel", "results", "core", "verdict.json"))
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(data, &got))
	for _, absent := range []string{"coverage_tree", "findings_tree", "coverage_by_file", "rulings"} {
		assert.NotContains(t, got, absent)
	}
	assert.Equal(t, map[string]any{
		"tool": "revive", "rule_id": "r", "severity": "error", "file_path": "a.go", "line": float64(3),
		"message": "m", "fingerprint": "fp", "status": "new", "provenance": "catalog",
	}, got["findings"].([]any)[0])
	assert.Equal(t, map[string]any{
		"rule": "deny", "source_pkg": "a", "target_pkg": "b", "message": "forbidden", "status": "existing",
	}, got["violations"].([]any)[0])
	assert.Equal(t, map[string]any{
		"has_previous": true, "new_count": float64(1), "fixed_count": float64(2), "existing_count": float64(3),
	}, got["delta"])
}

func TestTheReasonWhatWasFixedIsNotKnownSurvivesTheFile(t *testing.T) {
	workspace := t.TempDir()
	store := verdictfile.Store{}
	require.NoError(t, store.Save(context.Background(), workspace, []storedverdicts.Verdict{{
		Name: "core", Outcome: "pass", Delta: &storedverdicts.Delta{HasPrevious: true, NewCount: 1, WhyFixedUnknown: "the analysis is incomplete"},
	}}))

	loaded, err := store.Load(context.Background(), workspace)

	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	require.NotNil(t, loaded.Verdicts[0].Delta)
	assert.Equal(t, "the analysis is incomplete", loaded.Verdicts[0].Delta.WhyFixedUnknown)
}

func TestSave_WritesMultipleProjects(t *testing.T) {
	workspace := t.TempDir()
	verdicts := []storedverdicts.Verdict{
		{Name: "core", Outcome: "pass", CommitSHA: "abc123", Branch: "main"},
		{Name: "server", Outcome: "fail", CommitSHA: "abc123", Branch: "main"},
	}

	require.NoError(t, verdictfile.Store{}.Save(context.Background(), workspace, verdicts))

	for _, name := range []string{"core", "server"} {
		_, err := os.Stat(filepath.Join(workspace, ".gavel", "results", name, "verdict.json"))
		assert.NoError(t, err, "expected verdict.json for project %s", name)
	}
}

func TestSave_OverwritesExisting(t *testing.T) {
	workspace := t.TempDir()
	dir := filepath.Join(workspace, ".gavel", "results", "core")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "verdict.json"), []byte(`{"old":true}`), 0o644))

	err := verdictfile.Store{}.Save(context.Background(), workspace, []storedverdicts.Verdict{{Name: "core", Outcome: "fail", CommitSHA: "def456", Branch: "feat"}})
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(dir, "verdict.json"))
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, encjson.Unmarshal(data, &got))
	assert.Equal(t, "fail", got["verdict"])
	assert.Equal(t, "def456", got["commit_sha"])
}

func TestSave_MkdirAllError(t *testing.T) {
	err := verdictfile.Store{}.Save(context.Background(), "/dev/null/nope", []storedverdicts.Verdict{{Name: "core", Outcome: "pass"}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "cache core")
}

func TestSave_EmptyResults(t *testing.T) {
	require.NoError(t, verdictfile.Store{}.Save(context.Background(), t.TempDir(), nil))
}

func TestSave_PropagatesFirstError(t *testing.T) {
	err := verdictfile.Store{}.Save(context.Background(), "/dev/null/nope", []storedverdicts.Verdict{{Name: "a", Outcome: "pass"}, {Name: "b", Outcome: "pass"}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "cache a")
}

func TestLoadReadsVerdictsWrittenBySave(t *testing.T) {
	workspace := t.TempDir()
	coverage := 94.7
	saved := storedverdicts.Verdict{
		Name: "core", Outcome: "pass", CommitSHA: "abc123", Branch: "main",
		StartedAt:       time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC),
		CoveragePercent: &coverage,
		Findings: []storedverdicts.Finding{{
			Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", FilePath: "core/x.go", Line: 10,
			Message: "unchecked error", Fingerprint: "fp1", Status: "new", Provenance: "catalog",
		}},
		Delta: &storedverdicts.Delta{HasPrevious: true, NewCount: 1},
	}
	require.NoError(t, verdictfile.Store{}.Save(context.Background(), workspace, []storedverdicts.Verdict{saved}))

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)
	require.NoError(t, err)

	assert.Equal(t, []storedverdicts.Verdict{saved}, loaded.Verdicts)
	assert.Empty(t, loaded.Unreadable)
}

func TestLoadParsesExistingStatusAndAbsentCoverage(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "web", `{
      "name": "web",
      "verdict": "fail",
      "commit_sha": "deadbeef",
      "branch": "feature",
      "findings": [
        {"tool":"eslint","rule_id":"no-unused","severity":"warning",
         "file_path":"apps/web/x.ts","line":5,"message":"unused",
         "fingerprint":"fp9","status":"existing"}
      ],
      "delta": {"has_previous": true, "new_count": 0, "fixed_count": 2, "existing_count": 1}
    }`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)
	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)

	got := loaded.Verdicts[0]
	assert.Equal(t, "web", got.Name)
	assert.Equal(t, "fail", got.Outcome)
	assert.Nil(t, got.CoveragePercent, "absent coverage_percent must read as nil")
	require.Len(t, got.Findings, 1)
	assert.Equal(t, "existing", got.Findings[0].Status)
	require.NotNil(t, got.Delta)
	assert.Equal(t, 2, got.Delta.FixedCount)
}

func TestLoadReturnsErrNoResultsWhenDirAbsent(t *testing.T) {
	_, err := verdictfile.Store{}.Load(context.Background(), t.TempDir())
	assert.ErrorIs(t, err, storedverdicts.ErrNoResults)
}

func TestLoadSkipsUnparseableFilesAndReportsThem(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "core", `{"name":"core","verdict":"pass"}`)
	writeVerdictFixture(t, workspace, "web", `{ not json`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)
	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	assert.Equal(t, "core", loaded.Verdicts[0].Name)
	require.Len(t, loaded.Unreadable, 1)
	assert.Contains(t, loaded.Unreadable[0].Location, "web")
}

func TestLoadAFileThatIsNotAVerdictIsUnreadable(t *testing.T) {
	cases := map[string]string{
		"empty object":    `{}`,
		"null":            `null`,
		"no name":         `{"verdict":"pass"}`,
		"blank name":      `{"name":"  ","verdict":"pass"}`,
		"no outcome":      `{"name":"core"}`,
		"unknown outcome": `{"name":"core","verdict":"warning"}`,
		"another case":    `{"name":"core","verdict":"PASS"}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := t.TempDir()
			writeVerdictFixture(t, workspace, "core", content)
			writeVerdictFixture(t, workspace, "web", `{"name":"web","verdict":"pass"}`)

			loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

			require.NoError(t, err)
			require.Len(t, loaded.Verdicts, 1)
			assert.Equal(t, "web", loaded.Verdicts[0].Name)
			require.Len(t, loaded.Unreadable, 1)
			assert.Equal(t, "core", loaded.Unreadable[0].Project)
		})
	}
}

func TestLoadReadsTheVerdictOfAProjectWhoseNameHasASlash(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "core", `{"name":"core","verdict":"pass"}`)
	writeVerdictFixture(t, workspace, "payments/api", `{"name":"payments/api","verdict":"fail"}`)
	writeVerdictFixture(t, workspace, "payments/deep/worker", `{"name":"payments/deep/worker","verdict":"pass"}`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	assert.Empty(t, loaded.Unreadable)
	names := make([]string, 0, len(loaded.Verdicts))
	for _, verdict := range loaded.Verdicts {
		names = append(names, verdict.Name)
	}
	assert.ElementsMatch(t, []string{"core", "payments/api", "payments/deep/worker"}, names)
}

func TestTheNameOfAnUnreadableVerdictIsItsPathBelowTheResults(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "payments/api", `{ not json`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.ErrorIs(t, err, storedverdicts.ErrNoResults)
	require.Len(t, loaded.Unreadable, 1)
	assert.Equal(t, "payments/api", loaded.Unreadable[0].Project)
}

func TestLoadReturnsErrNoResultsWhenEveryFileCorrupt(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "web", `{ not json`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)
	require.ErrorIs(t, err, storedverdicts.ErrNoResults)
	assert.Len(t, loaded.Unreadable, 1)
}

func TestLoadReturnsErrNoResultsWhenThereIsNoVerdictFile(t *testing.T) {
	workspace := t.TempDir()
	results := filepath.Join(workspace, ".gavel", "results")
	require.NoError(t, os.MkdirAll(filepath.Join(results, "empty"), 0o755))

	_, err := verdictfile.Store{}.Load(context.Background(), workspace)

	assert.ErrorIs(t, err, storedverdicts.ErrNoResults)
}

func TestLoadSkipsNonDirectoryEntriesAndEmptyProjects(t *testing.T) {
	workspace := t.TempDir()
	results := filepath.Join(workspace, ".gavel", "results")
	require.NoError(t, os.MkdirAll(filepath.Join(results, "empty"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(results, "stray.txt"), []byte("x"), 0o644))
	writeVerdictFixture(t, workspace, "core", `{"name":"core","verdict":"pass"}`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)
	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	assert.Equal(t, "core", loaded.Verdicts[0].Name)
	assert.Empty(t, loaded.Unreadable)
}

func TestLoadMapsViolations(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "core", `{"name":"core","verdict":"fail","commit_sha":"c1",
		"violations":[{"rule":"deny","source_pkg":"a","target_pkg":"b","message":"forbidden","status":"new"}]}`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)
	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	require.Len(t, loaded.Verdicts[0].Violations, 1)
	assert.Equal(t, "deny", loaded.Verdicts[0].Violations[0].Rule)
	assert.Equal(t, "forbidden", loaded.Verdicts[0].Violations[0].Message)
}

func TestLoadErrorsWhenResultsPathIsNotADirectory(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "results"), []byte("x"), 0o644))

	_, err := verdictfile.Store{}.Load(context.Background(), workspace)
	require.Error(t, err)
	assert.NotErrorIs(t, err, storedverdicts.ErrNoResults)
}

func TestLoadErrorsWhenVerdictFileCannotBeRead(t *testing.T) {
	workspace := t.TempDir()
	dir := filepath.Join(workspace, ".gavel", "results", "core")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "verdict.json"), 0o755))

	_, err := verdictfile.Store{}.Load(context.Background(), workspace)
	require.Error(t, err)
	assert.NotErrorIs(t, err, storedverdicts.ErrNoResults)
}

func TestLoad_ReadsAVerdictFileWrittenBeforeGateFromExisted(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "core", `{"name":"core","verdict":"pass","judged_by":"local","findings_count":0}`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	assert.Empty(t, loaded.Unreadable)
	require.Len(t, loaded.Verdicts, 1)
	assert.Equal(t, "pass", loaded.Verdicts[0].Outcome)
}

func TestLoad_ReadsAVerdictFileWrittenByThePreviousVersion(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "core", `{
      "name": "core", "verdict": "fail", "judged_by": "server", "gate_from": "server", "server_url": "http://s",
      "commit_sha": "abc", "branch": "main", "started_at": "2025-06-20T10:00:00Z",
      "findings_count": 1, "violations_count": 0, "coverage_percent": 80.5, "new_code_coverage_percent": 0,
      "coverage_by_file": [{"file_path":"a.go","covered_lines":1,"total_lines":2,"percent":50,"covered":[1],"uncovered":[2]}],
      "rulings": [{"subtype":"code_quality","passed":false,"detail":"d","evaluated":true,"state":""}],
      "findings": [{"tool":"revive","rule_id":"r","severity":"warning","file_path":"a.go","line":2,"message":"m","fingerprint":"fp","status":"new","provenance":"bridge"}],
      "coverage_tree": {"name":"."},
      "findings_tree": {"name":"."},
      "delta": {"has_previous": true, "new_count": 1, "fixed_count": 0, "existing_count": 0, "findings_delta": 1, "violations_delta": 0}
    }`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	got := loaded.Verdicts[0]
	assert.Equal(t, time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC), got.StartedAt)
	assert.Equal(t, "bridge", got.Findings[0].Provenance)
	assert.Equal(t, &storedverdicts.Delta{HasPrevious: true, NewCount: 1}, got.Delta)
	require.NotNil(t, got.CoveragePercent)
	assert.InDelta(t, 80.5, *got.CoveragePercent, 0.001)
}

func TestAStoredVerdictWhoseStartDateCannotBeReadIsUnreadable(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "core", `{"name":"core","verdict":"pass","started_at":"yesterday"}`)
	writeVerdictFixture(t, workspace, "web", `{"name":"web","verdict":"pass","started_at":"2025-06-20T10:00:00Z"}`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	assert.Equal(t, "web", loaded.Verdicts[0].Name)
	require.Len(t, loaded.Unreadable, 1)
	assert.Equal(t, "core", loaded.Unreadable[0].Project)
}

func TestAStoredVerdictWithoutAStartDateIsStillRead(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "core", `{"name":"core","verdict":"pass"}`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	assert.True(t, loaded.Verdicts[0].StartedAt.IsZero())
	assert.Empty(t, loaded.Unreadable)
}

func TestAnAbsoluteRunAndTheToolsThatDidNotRunInFullSurviveTheFile(t *testing.T) {
	workspace := t.TempDir()
	saved := storedverdicts.Verdict{
		Name: "core", Outcome: "pass", Absolute: true,
		ToolFailures: []storedverdicts.ToolFailure{{Tool: "revive", Reason: "timed out", Degraded: true}}, AnalysisIncomplete: true,
	}
	require.NoError(t, verdictfile.Store{}.Save(context.Background(), workspace, []storedverdicts.Verdict{saved}))

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	assert.True(t, loaded.Verdicts[0].Absolute)
	assert.Equal(t, saved.ToolFailures, loaded.Verdicts[0].ToolFailures)
	assert.True(t, loaded.Verdicts[0].AnalysisIncomplete)
}

func TestTheNotesOfARunSurviveTheFile(t *testing.T) {
	workspace := t.TempDir()
	saved := storedverdicts.Verdict{
		Name: "core", Outcome: "pass",
		Notes: []storedverdicts.Note{{Code: "no_baseline", Text: "No baseline to compare with: every finding counts as new."}},
	}
	require.NoError(t, verdictfile.Store{}.Save(context.Background(), workspace, []storedverdicts.Verdict{saved}))

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	assert.Equal(t, saved.Notes, loaded.Verdicts[0].Notes)
}

func TestAVerdictFileWithoutTheseFieldsReadsAsAnOrdinaryCompleteRun(t *testing.T) {
	workspace := t.TempDir()
	writeVerdictFixture(t, workspace, "core", `{"name":"core","verdict":"pass"}`)

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	assert.False(t, loaded.Verdicts[0].Absolute)
	assert.Empty(t, loaded.Verdicts[0].ToolFailures)
	assert.Empty(t, loaded.Verdicts[0].Notes, "a file written before the notes has none")
}

func writeVerdictFixture(t *testing.T, workspace, project, body string) {
	t.Helper()
	dir := filepath.Join(workspace, ".gavel", "results", project)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "verdict.json"), []byte(body), 0o644))
}

func TestWhetherTheRunWasComparedSurvivesTheFile(t *testing.T) {
	workspace := t.TempDir()
	saved := storedverdicts.Verdict{Name: "core", Outcome: "pass", Compared: true, Delta: &storedverdicts.Delta{HasPrevious: true}}
	require.NoError(t, verdictfile.Store{}.Save(context.Background(), workspace, []storedverdicts.Verdict{saved}))

	loaded, err := verdictfile.Store{}.Load(context.Background(), workspace)

	require.NoError(t, err)
	require.Len(t, loaded.Verdicts, 1)
	assert.True(t, loaded.Verdicts[0].Compared)
}

func TestAResultsFolderOfAProjectThatIsALinkToOutsideIsNeitherWrittenNorForgotten(t *testing.T) {
	workspace := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	require.NoError(t, os.MkdirAll(outside, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "verdict.json"), []byte("mine\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel", "results"), 0o755))
	link := filepath.Join(workspace, ".gavel", "results", "core")
	require.NoError(t, os.Symlink(outside, link))
	store := verdictfile.Store{}

	saveErr := store.Save(context.Background(), workspace, []storedverdicts.Verdict{{Name: "core", Outcome: "pass"}})
	forgetErr := store.Forget(context.Background(), workspace, []string{"core"})

	require.Error(t, saveErr)
	require.Error(t, forgetErr)
	assert.Contains(t, saveErr.Error(), link)
	assert.Contains(t, forgetErr.Error(), link)
	kept, err := os.ReadFile(filepath.Join(outside, "verdict.json"))
	require.NoError(t, err)
	assert.Equal(t, "mine\n", string(kept))
}

func TestANameThatCrossesALinkToOutsideIsNeitherWrittenNorForgotten(t *testing.T) {
	base := t.TempDir()
	workspace := filepath.Join(base, "work")
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel", "results"), 0o755))
	require.NoError(t, os.Symlink("../..", filepath.Join(workspace, ".gavel", "results", "up")))
	store := verdictfile.Store{}

	saveErr := store.Save(context.Background(), workspace, []storedverdicts.Verdict{{Name: "up/x", Outcome: "pass"}})

	require.Error(t, saveErr)
	assert.NoDirExists(t, filepath.Join(workspace, "x"))
	assert.Error(t, store.Forget(context.Background(), workspace, []string{"up/x"}))
}

func TestTheGavelFolderAndTheResultsFolderMayThemselvesBeLinks(t *testing.T) {
	for name, link := range map[string]func(t *testing.T, workspace, real string){
		"the gavel folder": func(t *testing.T, workspace, real string) {
			t.Helper()
			require.NoError(t, os.MkdirAll(real, 0o755))
			require.NoError(t, os.Symlink(real, filepath.Join(workspace, ".gavel")))
		},
		"the results folder": func(t *testing.T, workspace, real string) {
			t.Helper()
			require.NoError(t, os.MkdirAll(real, 0o755))
			require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
			require.NoError(t, os.Symlink(real, filepath.Join(workspace, ".gavel", "results")))
		},
	} {
		workspace := t.TempDir()
		link(t, workspace, filepath.Join(t.TempDir(), "kept-elsewhere"))
		store := verdictfile.Store{}

		require.NoError(t, store.Save(context.Background(), workspace, []storedverdicts.Verdict{{Name: "core", Outcome: "pass"}}), name)
		assert.FileExists(t, filepath.Join(workspace, ".gavel", "results", "core", "verdict.json"), name)
		require.NoError(t, store.Forget(context.Background(), workspace, []string{"core"}), name)
		assert.NoFileExists(t, filepath.Join(workspace, ".gavel", "results", "core", "verdict.json"), name)
	}
}

func TestLoad_TwoRunsOfTheSameSecondKeepWhichStartedFirst(t *testing.T) {
	workspace := t.TempDir()
	store := verdictfile.Store{}
	earlier := time.Date(2026, 1, 2, 3, 4, 5, 100, time.UTC)
	later := earlier.Add(time.Millisecond)

	require.NoError(t, store.Save(context.Background(), workspace, []storedverdicts.Verdict{
		{Name: "one", Outcome: "pass", CommitSHA: "c1", StartedAt: earlier},
		{Name: "two", Outcome: "pass", CommitSHA: "c2", StartedAt: later},
	}))

	loaded, err := store.Load(context.Background(), workspace)
	require.NoError(t, err)
	started := map[string]time.Time{}
	for _, verdict := range loaded.Verdicts {
		started[verdict.Name] = verdict.StartedAt
	}
	assert.Equal(t, map[string]time.Time{"one": earlier, "two": later}, started)
}

func TestTheChangesThatWereNotCommittedSurviveTheFileAndAnOldFileWithoutThemIsReadAsToday(t *testing.T) {
	workspace := t.TempDir()
	store := verdictfile.Store{}
	require.NoError(t, store.Save(context.Background(), workspace, []storedverdicts.Verdict{
		{Name: "core", Outcome: "pass", UncommittedChanges: []string{"a.go", "dir/b c.go"}},
		{Name: "web", Outcome: "pass"},
	}))
	data, err := os.ReadFile(filepath.Join(workspace, ".gavel", "results", "web", "verdict.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "uncommitted_changes", "a clean run writes nothing new")
	writeVerdictFixture(t, workspace, "old", `{"name":"old","verdict":"pass","commit_sha":"abc"}`)

	loaded, err := store.Load(context.Background(), workspace)

	require.NoError(t, err)
	byName := map[string]storedverdicts.Verdict{}
	for _, each := range loaded.Verdicts {
		byName[each.Name] = each
	}
	assert.Equal(t, []string{"a.go", "dir/b c.go"}, byName["core"].UncommittedChanges)
	assert.Empty(t, byName["web"].UncommittedChanges)
	assert.Empty(t, byName["old"].UncommittedChanges)
	assert.Empty(t, loaded.Unreadable)
}
