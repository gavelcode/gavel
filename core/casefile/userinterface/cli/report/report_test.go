package report_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/infrastructure/verdictfile"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/report"
)

type fakePublisher struct {
	received    reportchecks.CheckRun
	result      reportchecks.Published
	err         error
	commentedPR int
	commentBody string
	commentErr  error
}

func (fake *fakePublisher) Publish(_ context.Context, checkRun reportchecks.CheckRun) (reportchecks.Published, error) {
	fake.received = checkRun
	return fake.result, fake.err
}

func (fake *fakePublisher) UpsertComment(_ context.Context, prNumber int, body string) error {
	fake.commentedPR = prNumber
	fake.commentBody = body
	return fake.commentErr
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func runReport(workspace string, publisher reportchecks.Publisher, arguments ...string) (string, error) {
	command := report.NewCommand(
		verdictfile.Store{},
		func() (string, error) { return workspace, nil },
		func(string, string) (reportchecks.Publisher, error) { return publisher, nil },
	)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs(arguments)
	err := command.Execute()
	return output.String(), err
}

func writeVerdict(t *testing.T, workspace, project, content string) {
	t.Helper()
	dir := filepath.Join(workspace, ".gavel", "results", project)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "verdict.json"), []byte(content), 0o644))
}

func TestNewCommandUsesReportVerb(t *testing.T) {
	command := report.NewCommand(nil, nil, nil)
	assert.Equal(t, "report", command.Use)
}

func TestNewCommandRegistersEverySpecFlag(t *testing.T) {
	command := report.NewCommand(nil, nil, nil)
	for _, name := range []string{
		"to", "github-token", "repo", "commit", "check-name", "new-only", "project",
	} {
		assert.NotNilf(t, command.Flags().Lookup(name), "flag --%s must be registered", name)
	}
}

func TestReportDeliversCachedVerdict(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"fail","commit_sha":"abc",
		"findings":[{"severity":"error","file_path":"a.go","line":3,"message":"boom","status":"new"}]}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "https://github.com/o/r/runs/1"}}

	output, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")
	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, publisher.received.Conclusion)
	require.Len(t, publisher.received.Annotations, 1)
	assert.Equal(t, "a.go", publisher.received.Annotations[0].Path)
	assert.Contains(t, output, "https://github.com/o/r/runs/1")
}

func TestReportUsesCachedCommitWhenFlagUnset(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"cafebabe"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")
	require.NoError(t, err)
	assert.Equal(t, "cafebabe", publisher.received.HeadSHA,
		"must attach to the commit judge recorded, not an env default")
}

func TestReportErrorsWhenCommitSHAMissing(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass"}`)

	_, err := runReport(workspace, &fakePublisher{}, "--repo=o/r", "--github-token=tok")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "commit")
}

func TestReportReportsOnlyTheLatestRun(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"fail","commit_sha":"c1","started_at":"2026-07-04T10:00:00Z"}`)
	writeVerdict(t, workspace, "cli", `{"name":"cli","verdict":"pass","commit_sha":"c2","started_at":"2026-07-04T11:00:00Z"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")
	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionSuccess, publisher.received.Conclusion,
		"the stale failing core verdict from an earlier run must be dropped")
	assert.Equal(t, "c2", publisher.received.HeadSHA)
}

func TestReportReportsEveryProjectOfTheCommitOfTheNewestRun(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "old", `{"name":"old","verdict":"fail","commit_sha":"c0","started_at":"2026-07-04T09:00:00Z"}`)
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"fail","commit_sha":"c1","started_at":"2026-07-04T10:00:00Z"}`)
	writeVerdict(t, workspace, "cli", `{"name":"cli","verdict":"pass","commit_sha":"c1","started_at":"2026-07-04T10:00:07Z"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	output, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")

	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, publisher.received.Conclusion, "a failed project of the commit must not end in a green check")
	assert.Contains(t, publisher.received.Summary, "core")
	assert.Contains(t, publisher.received.Summary, "cli")
	assert.NotContains(t, publisher.received.Summary, "old")
	assert.Contains(t, output, "Reported 2 project(s)")
}

func TestReportFailsTheCheckWhenAVerdictCannotBeRead(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	writeVerdict(t, workspace, "web", `{ not json`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")

	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, publisher.received.Conclusion)
	assert.Contains(t, publisher.received.Summary, "web")
	assert.Contains(t, publisher.received.Summary, "gavel judge")
}

func TestReportWithAProjectIgnoresTheUnreadableVerdictOfAnother(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	writeVerdict(t, workspace, "web", `{ not json`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--project=core", "--repo=o/r", "--github-token=tok")

	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionSuccess, publisher.received.Conclusion)
}

func TestReportWithAProjectWhoseVerdictCannotBeReadFailsTheCheck(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "web", `{ not json`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--project=web", "--commit=c1", "--repo=o/r", "--github-token=tok")

	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, publisher.received.Conclusion)
	assert.Contains(t, publisher.received.Summary, "web")
}

func TestReportFailsTheCheckForAProjectWhoseNameHasASlash(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1","started_at":"2026-07-04T10:00:00Z"}`)
	writeVerdict(t, workspace, "payments/api", `{"name":"payments/api","verdict":"fail","commit_sha":"c1","started_at":"2026-07-04T10:00:07Z"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	output, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")

	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, publisher.received.Conclusion)
	assert.Contains(t, publisher.received.Summary, "payments/api")
	assert.Contains(t, output, "Reported 2 project(s)")
}

func TestReportPassesTheCheckWhenTheProjectWithASlashPasses(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	writeVerdict(t, workspace, "payments/api", `{"name":"payments/api","verdict":"pass","commit_sha":"c1"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")

	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionSuccess, publisher.received.Conclusion)
}

func TestReportNamesAnUnreadableVerdictOfAProjectWithASlashByItsPath(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	writeVerdict(t, workspace, "payments/api", `{ not json`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")
	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, publisher.received.Conclusion)
	assert.Contains(t, publisher.received.Summary, "payments/api")

	_, err = runReport(workspace, publisher, "--project=payments/api", "--commit=c1", "--repo=o/r", "--github-token=tok")
	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionFailure, publisher.received.Conclusion)
}

func TestReportWarnsAboutSkippedFiles(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	writeVerdict(t, workspace, "web", `{ not json`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	output, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")
	require.NoError(t, err)
	assert.Contains(t, output, "warning")
	assert.Contains(t, output, "web")
}

func TestReportPropagatesWarningWriteError(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	writeVerdict(t, workspace, "web", `{ not json`)

	command := report.NewCommand(
		verdictfile.Store{},
		func() (string, error) { return workspace, nil },
		func(string, string) (reportchecks.Publisher, error) {
			return &fakePublisher{result: reportchecks.Published{URL: "u"}}, nil
		},
	)
	command.SetOut(failingWriter{})
	command.SetErr(failingWriter{})
	command.SetArgs([]string{"--repo=o/r", "--github-token=tok"})

	require.Error(t, command.Execute())
}

func TestReportPropagatesFinalWriteError(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)

	command := report.NewCommand(
		verdictfile.Store{},
		func() (string, error) { return workspace, nil },
		func(string, string) (reportchecks.Publisher, error) {
			return &fakePublisher{result: reportchecks.Published{URL: "u"}}, nil
		},
	)
	command.SetOut(failingWriter{})
	command.SetErr(failingWriter{})
	command.SetArgs([]string{"--repo=o/r", "--github-token=tok"})

	require.Error(t, command.Execute())
}

func TestReportValidatesPublisherBeforeTouchingWorkspace(t *testing.T) {
	command := report.NewCommand(
		verdictfile.Store{},
		func() (string, error) {
			t.Fatal("workspace resolved before the publisher was validated")
			return "", nil
		},
		func(string, string) (reportchecks.Publisher, error) {
			return nil, errors.New("bad config")
		},
	)
	command.SetOut(&bytes.Buffer{})
	command.SetErr(&bytes.Buffer{})
	command.SetArgs([]string{"--repo=o/r", "--github-token=t"})

	err := command.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bad config")
}

func TestReportErrorsWhenProjectHasNoVerdict(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)

	_, err := runReport(workspace, &fakePublisher{}, "--project=ghost", "--repo=o/r", "--github-token=tok")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ghost")
}

func TestReportPropagatesWorkspaceError(t *testing.T) {
	command := report.NewCommand(
		verdictfile.Store{},
		func() (string, error) { return "", errors.New("no workspace") },
		func(string, string) (reportchecks.Publisher, error) { return &fakePublisher{}, nil },
	)
	command.SetOut(&bytes.Buffer{})
	command.SetArgs([]string{"--repo=o/r", "--github-token=tok"})

	err := command.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no workspace")
}

func TestReportPropagatesPublishError(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	publisher := &fakePublisher{err: errors.New("api down")}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "api down")
}

func TestReportPropagatesLoadError(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "results"), []byte("x"), 0o644))

	_, err := runReport(workspace, &fakePublisher{}, "--repo=o/r", "--github-token=tok")
	require.Error(t, err)
}

func TestReportPostsStickyCommentWhenPRSet(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok", "--pr=7")
	require.NoError(t, err)
	assert.Equal(t, 7, publisher.commentedPR)
	assert.Contains(t, publisher.commentBody, "Gavel verdict")
}

func TestReportSkipsCommentWithoutPR(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok")
	require.NoError(t, err)
	assert.Equal(t, 0, publisher.commentedPR)
}

func TestReportPropagatesCommentError(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}, commentErr: errors.New("comment failed")}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok", "--pr=7")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "comment failed")
}

func TestReportErrorsWithoutCache(t *testing.T) {
	_, err := runReport(t.TempDir(), &fakePublisher{}, "--repo=o/r", "--github-token=tok")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gavel judge")
}

func TestReportRejectsUnsupportedSink(t *testing.T) {
	_, err := runReport(t.TempDir(), &fakePublisher{}, "--to=gitlab")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gitlab")
}

func TestReportFiltersByProject(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	writeVerdict(t, workspace, "web", `{"name":"web","verdict":"fail","commit_sha":"c1"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "https://example.test/1"}}

	_, err := runReport(workspace, publisher, "--project=core", "--repo=o/r", "--github-token=tok")
	require.NoError(t, err)
	assert.Equal(t, reportchecks.ConclusionSuccess, publisher.received.Conclusion)
}

func TestReportTreatsANegativePullRequestAsNone(t *testing.T) {
	workspace := t.TempDir()
	writeVerdict(t, workspace, "core", `{"name":"core","verdict":"pass","commit_sha":"c1"}`)
	publisher := &fakePublisher{result: reportchecks.Published{URL: "u"}}

	_, err := runReport(workspace, publisher, "--repo=o/r", "--github-token=tok", "--pr=-3")

	require.NoError(t, err)
	assert.Equal(t, 0, publisher.commentedPR)
}
