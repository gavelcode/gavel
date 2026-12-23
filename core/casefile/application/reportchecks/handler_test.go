package reportchecks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
)

type fakePublisher struct {
	calls      []string
	published  reportchecks.CheckRun
	result     reportchecks.Published
	publishErr error
	commentPR  int
	commentErr error
	commentTxt string
}

func (f *fakePublisher) Publish(_ context.Context, checkRun reportchecks.CheckRun) (reportchecks.Published, error) {
	f.calls = append(f.calls, "publish")
	f.published = checkRun
	return f.result, f.publishErr
}

func (f *fakePublisher) UpsertComment(_ context.Context, prNumber int, body string) error {
	f.calls = append(f.calls, "comment")
	f.commentPR = prNumber
	f.commentTxt = body
	return f.commentErr
}

func checkRun() reportchecks.CheckRun {
	return reportchecks.CheckRun{
		Name: "gavel", HeadSHA: "abc123", Conclusion: reportchecks.ConclusionFailure,
		Title: "Gavel: quality gate failed", Summary: "## Gavel verdict",
		Annotations: []reportchecks.Annotation{{Path: "a.go", StartLine: 1, EndLine: 1, Level: reportchecks.LevelFailure, Message: "boom"}},
	}
}

func TestHandler_PublishesTheCheckRunAndReturnsItsURL(t *testing.T) {
	publisher := &fakePublisher{result: reportchecks.Published{CheckRunID: 42, URL: "https://github.test/runs/42"}}
	cmd, err := reportchecks.NewCommand(checkRun(), 0)
	require.NoError(t, err)

	result, err := reportchecks.NewHandler(publisher).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, "https://github.test/runs/42", result.URL)
	assert.Equal(t, checkRun(), publisher.published)
	assert.Equal(t, []string{"publish"}, publisher.calls)
}

func TestHandler_UpdatesTheCommentAfterPublishingWhenThereIsAPullRequest(t *testing.T) {
	publisher := &fakePublisher{}
	cmd, err := reportchecks.NewCommand(checkRun(), 7)
	require.NoError(t, err)

	_, err = reportchecks.NewHandler(publisher).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"publish", "comment"}, publisher.calls)
	assert.Equal(t, 7, publisher.commentPR)
	assert.Equal(t, "## Gavel verdict", publisher.commentTxt)
}

func TestHandler_DoesNotCommentWhenPublishingFails(t *testing.T) {
	errDown := errors.New("down")
	publisher := &fakePublisher{publishErr: errDown}
	cmd, err := reportchecks.NewCommand(checkRun(), 7)
	require.NoError(t, err)

	_, err = reportchecks.NewHandler(publisher).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, errDown)
	assert.Equal(t, "down", err.Error())
	assert.Equal(t, []string{"publish"}, publisher.calls)
}

func TestHandler_ReturnsTheCommentError(t *testing.T) {
	errDown := errors.New("comment down")
	publisher := &fakePublisher{commentErr: errDown}
	cmd, err := reportchecks.NewCommand(checkRun(), 7)
	require.NoError(t, err)

	_, err = reportchecks.NewHandler(publisher).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, errDown)
}

func TestNewCommand_RejectsInvalidInput(t *testing.T) {
	noName := checkRun()
	noName.Name = ""
	noSHA := checkRun()
	noSHA.HeadSHA = " "
	noConclusion := checkRun()
	noConclusion.Conclusion = "neutral"

	for name, run := range map[string]reportchecks.CheckRun{"name": noName, "sha": noSHA, "conclusion": noConclusion} {
		t.Run(name, func(t *testing.T) {
			_, err := reportchecks.NewCommand(run, 0)

			require.ErrorIs(t, err, reportchecks.ErrInvalidCommand)
		})
	}
	_, err := reportchecks.NewCommand(checkRun(), -1)
	require.ErrorIs(t, err, reportchecks.ErrInvalidCommand)
}

func TestNewCommand_CopiesTheAnnotations(t *testing.T) {
	run := checkRun()
	cmd, err := reportchecks.NewCommand(run, 0)
	require.NoError(t, err)

	run.Annotations[0].Message = "changed"

	assert.Equal(t, "boom", cmd.CheckRun().Annotations[0].Message)
}

func TestNewHandler_RejectsAMissingPublisher(t *testing.T) {
	assert.Panics(t, func() { reportchecks.NewHandler(nil) })
}
