package gavelserver_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
)

const refusalProblem = `{"title":"Forbidden","detail":"missing scope: write"}`

func answering(t *testing.T, status int) *gavelserver.Client {
	t.Helper()
	return answeringWithToken(t, status, "tok")
}

func answeringWithToken(t *testing.T, status int, token string) *gavelserver.Client {
	t.Helper()
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(status)
		writeBody(t, writer, refusalProblem)
	}))
	t.Cleanup(testSrv.Close)
	client, err := gavelserver.New(testSrv.URL, token, gavelserver.WithFinalizePause(0))
	require.NoError(t, err)
	return client
}

func callsOfTheServer() map[string]func(client *gavelserver.Client) error {
	ctx := context.Background()
	return map[string]func(client *gavelserver.Client) error{
		"FindProject": func(client *gavelserver.Client) error {
			_, err := client.FindProject(ctx, "core")
			return fmt.Errorf("FindProject: %w", err)
		},
		"OpenCaseFile": func(client *gavelserver.Client) error {
			_, err := client.OpenCaseFile(ctx, sourceCaseFile, "abc", "main", startedAt, false, nil)
			return fmt.Errorf("OpenCaseFile: %w", err)
		},
		"IngestEvidence": func(client *gavelserver.Client) error {
			return client.IngestEvidence(ctx, sourceCaseFile, evidenceOf(reported("a")))
		},
		"Finalize": func(client *gavelserver.Client) error {
			_, err := client.Finalize(ctx, sourceCaseFile, sendtoserver.Report{Tests: "passed"})
			return fmt.Errorf("Finalize: %w", err)
		},
		"FetchBaseline": func(client *gavelserver.Client) error {
			_, err := client.FetchBaseline(ctx, "core")
			return fmt.Errorf("FetchBaseline: %w", err)
		},
		"PublishedGate": func(client *gavelserver.Client) error {
			_, err := client.PublishedGate(ctx, "core")
			return fmt.Errorf("PublishedGate: %w", err)
		},
		"FilePleading": func(client *gavelserver.Client) error {
			return client.FilePleading(ctx, sendtoserver.PleadingFiling{Project: "core", Number: 1, Title: "t", Petitioner: "a", SourceBranch: "b", TargetBranch: "c", CommitSHA: "abc", RunBranch: "b"})
		},
		"UploadSource": func(client *gavelserver.Client) error {
			upload, err := client.UploadSource(ctx, sourceCaseFile, []sendtoserver.SourceFile{{Path: "x.go", Content: "x"}})
			if err != nil {
				return fmt.Errorf("UploadSource: %w", err)
			}
			return upload.Failed[0].Err
		},
	}
}

func TestEveryCallAnswersARefusalTheSameWay(t *testing.T) {
	for name, call := range callsOfTheServer() {
		t.Run(name, func(t *testing.T) {
			err := call(answering(t, http.StatusForbidden))

			require.ErrorIs(t, err, sendtoserver.ErrForbidden)
			assert.Contains(t, err.Error(), "status 403")
			assert.Contains(t, err.Error(), "Forbidden: missing scope: write")
		})
	}
}

func TestEveryCallSaysWhyTheServerFailed(t *testing.T) {
	for name, call := range callsOfTheServer() {
		t.Run(name, func(t *testing.T) {
			err := call(answering(t, http.StatusUnprocessableEntity))

			require.Error(t, err)
			require.NotErrorIs(t, err, sendtoserver.ErrForbidden)
			assert.Contains(t, err.Error(), "status 422")
			assert.Contains(t, err.Error(), "Forbidden: missing scope: write")
		})
	}
}

func TestTheCallsOfTheRunsKeepTheirOwnForbiddenFailureAndSayWhy(t *testing.T) {
	ctx := context.Background()
	calls := map[string]func(client *gavelserver.Client) error{
		"DefaultBranch": func(client *gavelserver.Client) error {
			_, err := client.DefaultBranch(ctx, "core")
			return fmt.Errorf("DefaultBranch: %w", err)
		},
		"ListRuns": func(client *gavelserver.Client) error {
			_, err := client.ListRuns(ctx, "core", "", 10)
			return fmt.Errorf("ListRuns: %w", err)
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			refused := call(answering(t, http.StatusForbidden))
			failed := call(answering(t, http.StatusInternalServerError))

			require.ErrorIs(t, refused, listserverruns.ErrForbidden)
			require.NotErrorIs(t, refused, sendtoserver.ErrForbidden)
			assert.Contains(t, refused.Error(), "Forbidden: missing scope: write")
			assert.Contains(t, failed.Error(), "status 500")
			assert.Contains(t, failed.Error(), "Forbidden: missing scope: write")
		})
	}
}

func answeringHTML(t *testing.T, status int) *gavelserver.Client {
	t.Helper()
	testSrv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		writer.WriteHeader(status)
		writeBody(t, writer, "<html><body>Welcome</body></html>")
	}))
	t.Cleanup(testSrv.Close)
	client, err := gavelserver.New(testSrv.URL, "tok", gavelserver.WithFinalizePause(0))
	require.NoError(t, err)
	return client
}

func TestEveryCallSaysThatAnAddressIsNotAGavelServerWhateverItAnswers(t *testing.T) {
	ctx := context.Background()
	calls := callsOfTheServer()
	calls["DefaultBranch"] = func(client *gavelserver.Client) error {
		_, err := client.DefaultBranch(ctx, "core")
		return fmt.Errorf("DefaultBranch: %w", err)
	}
	calls["ListRuns"] = func(client *gavelserver.Client) error {
		_, err := client.ListRuns(ctx, "core", "", 10)
		return fmt.Errorf("ListRuns: %w", err)
	}
	for _, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusBadGateway} {
		for name, call := range calls {
			t.Run(fmt.Sprintf("%s %d", name, status), func(t *testing.T) {
				err := call(answeringHTML(t, status))

				require.Error(t, err)
				assert.Contains(t, err.Error(), "without the problem document of the API")
				assert.Contains(t, err.Error(), "that address is not a gavel server")
				assert.NotContains(t, err.Error(), "status 200")
			})
		}
	}
}

func TestEveryCallSaysWhatToDoWhenTheServerDoesNotKnowWhoAsks(t *testing.T) {
	ctx := context.Background()
	calls := callsOfTheServer()
	calls["DefaultBranch"] = func(client *gavelserver.Client) error {
		_, err := client.DefaultBranch(ctx, "core")
		return fmt.Errorf("DefaultBranch: %w", err)
	}
	calls["ListRuns"] = func(client *gavelserver.Client) error {
		_, err := client.ListRuns(ctx, "core", "", 10)
		return fmt.Errorf("ListRuns: %w", err)
	}
	for name, call := range calls {
		t.Run(name+" without a token", func(t *testing.T) {
			err := call(answeringWithToken(t, http.StatusUnauthorized, ""))

			require.ErrorIs(t, err, sendtoserver.ErrNotAuthenticated)
			require.ErrorIs(t, err, listserverruns.ErrNotAuthenticated)
			require.NotErrorIs(t, err, sendtoserver.ErrForbidden)
			assert.Contains(t, err.Error(), "no token was given")
			assert.Contains(t, err.Error(), "GAVEL_TOKEN or --token")
		})
		t.Run(name+" with a token", func(t *testing.T) {
			err := call(answeringWithToken(t, http.StatusUnauthorized, "tok"))

			require.ErrorIs(t, err, sendtoserver.ErrNotAuthenticated)
			require.ErrorIs(t, err, listserverruns.ErrNotAuthenticated)
			assert.Contains(t, err.Error(), "does not accept the token")
			assert.Contains(t, err.Error(), "revoked, expired or of another server, or its owner or the organization is not active")
			assert.Contains(t, err.Error(), "give another one with GAVEL_TOKEN or --token")
		})
	}
}
