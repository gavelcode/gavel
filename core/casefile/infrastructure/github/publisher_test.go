package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/infrastructure/github"
)

func TestPublishCreatesCheckRun(t *testing.T) {
	var method, calledPath, authorization string
	requestBody := map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		method, calledPath, authorization = request.Method, request.URL.Path, request.Header.Get("Authorization")
		readJSON(t, request, &requestBody)
		writer.WriteHeader(http.StatusCreated)
		writeBody(t, writer, `{"id": 42, "html_url": "https://github.com/octo/repo/runs/42"}`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)

	checkRun := reportchecks.Report{
		Name: "gavel", HeadSHA: "abc123", Conclusion: reportchecks.ConclusionFailure,
		Findings: []reportchecks.Finding{{Path: "a.go", Line: 1, Severity: "error", Message: "boom"}},
	}
	result, err := publisher.Publish(context.Background(), checkRun)
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, method)
	assert.Equal(t, "/repos/octo/repo/check-runs", calledPath)
	assert.Contains(t, authorization, "secret")
	assert.Equal(t, "abc123", requestBody["head_sha"])
	assert.Equal(t, "failure", requestBody["conclusion"])
	assert.Equal(t, "completed", requestBody["status"])
	assert.EqualValues(t, 42, result.CheckRunID)
	assert.Equal(t, "https://github.com/octo/repo/runs/42", result.URL)
}

type capturedRequest struct {
	Method      string
	Path        string
	Annotations int
}

func TestPublishBatchesAnnotationsAcrossCreateAndPatch(t *testing.T) {
	var captured []capturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload struct {
			Output struct {
				Annotations []any `json:"annotations"`
			} `json:"output"`
		}
		readJSON(t, request, &payload)
		captured = append(captured, capturedRequest{request.Method, request.URL.Path, len(payload.Output.Annotations)})
		writer.WriteHeader(http.StatusCreated)
		writeBody(t, writer, `{"id": 7, "html_url": "https://example.test/7"}`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)

	findings := make([]reportchecks.Finding, 51)
	for index := range findings {
		findings[index] = reportchecks.Finding{Path: "a.go", Line: 1, Severity: "warning", Message: "m"}
	}
	_, err = publisher.Publish(context.Background(), reportchecks.Report{
		Name: "gavel", HeadSHA: "head", Conclusion: reportchecks.ConclusionFailure, Findings: findings,
	})
	require.NoError(t, err)

	require.Len(t, captured, 2)
	assert.Equal(t, http.MethodPost, captured[0].Method)
	assert.Equal(t, "/repos/octo/repo/check-runs", captured[0].Path)
	assert.Equal(t, 50, captured[0].Annotations)
	assert.Equal(t, http.MethodPatch, captured[1].Method)
	assert.Equal(t, "/repos/octo/repo/check-runs/7", captured[1].Path)
	assert.Equal(t, 1, captured[1].Annotations)
}

func TestPublishReturnsErrorOnFailureStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusUnprocessableEntity)
		writeBody(t, writer, `{"message":"invalid"}`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	_, err = publisher.Publish(context.Background(), reportchecks.Report{Name: "gavel", HeadSHA: "abc"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "422")
}

func TestPublishReturnsErrorOnMalformedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusCreated)
		writeBody(t, writer, `not json`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	_, err = publisher.Publish(context.Background(), reportchecks.Report{Name: "gavel", HeadSHA: "abc"})
	require.Error(t, err)
}

func TestPublishReturnsErrorWhenServerUnreachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	unreachable := server.URL
	server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: unreachable})
	require.NoError(t, err)
	_, err = publisher.Publish(context.Background(), reportchecks.Report{Name: "gavel", HeadSHA: "abc"})
	require.Error(t, err)
}

func TestUpsertCommentCreatesWhenNoneExists(t *testing.T) {
	var method, calledPath, requestBody string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet {
			writer.WriteHeader(http.StatusOK)
			writeBody(t, writer, `[]`)
			return
		}
		rawBody, readErr := io.ReadAll(request.Body)
		assert.NoError(t, readErr)
		method, calledPath, requestBody = request.Method, request.URL.Path, string(rawBody)
		writer.WriteHeader(http.StatusCreated)
		writeBody(t, writer, `{"id": 1}`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	require.NoError(t, publisher.UpsertComment(context.Background(), 7, reportchecks.Report{Projects: []reportchecks.Project{{Name: "the-summary"}}}))

	assert.Equal(t, http.MethodPost, method)
	assert.Equal(t, "/repos/octo/repo/issues/7/comments", calledPath)
	assert.Contains(t, requestBody, "the-summary")
	assert.Contains(t, requestBody, "gavel-report")
}

func TestUpsertCommentUpdatesExisting(t *testing.T) {
	var method, calledPath string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet {
			writer.WriteHeader(http.StatusOK)
			writeBody(t, writer, `[{"id": 42, "body": "<!-- gavel-report -->\nold"}]`)
			return
		}
		method, calledPath = request.Method, request.URL.Path
		writer.WriteHeader(http.StatusOK)
		writeBody(t, writer, `{"id": 42}`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	require.NoError(t, publisher.UpsertComment(context.Background(), 7, reportchecks.Report{}))

	assert.Equal(t, http.MethodPatch, method)
	assert.Equal(t, "/repos/octo/repo/issues/comments/42", calledPath)
}

type commentThread struct {
	existing string
	method   string
	path     string
	body     string
}

func upsertOver(t *testing.T, thread *commentThread, report reportchecks.Report) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet {
			writeBody(t, writer, thread.existing)
			return
		}
		var payload struct {
			Body string `json:"body"`
		}
		readJSON(t, request, &payload)
		thread.method, thread.path, thread.body = request.Method, request.URL.Path, payload.Body
		writer.WriteHeader(http.StatusOK)
		writeBody(t, writer, `{"id": 1}`)
	}))
	defer server.Close()
	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	require.NoError(t, publisher.UpsertComment(context.Background(), 7, report))
}

func TestUpsertComment_AnotherCheckNameDoesNotTakeTheCommentOfTheDefaultOne(t *testing.T) {
	thread := &commentThread{existing: `[{"id": 42, "body": "<!-- gavel-report -->\nthe one of gavel"}]`}

	upsertOver(t, thread, reportchecks.Report{Name: "gavel-web"})

	assert.Equal(t, http.MethodPost, thread.method, "a check with another name has its own comment")
	assert.Equal(t, "/repos/octo/repo/issues/7/comments", thread.path)
	assert.True(t, strings.HasPrefix(thread.body, "<!-- gavel-report:gavel-web -->\n"), thread.body)
}

func TestUpsertComment_ACheckUpdatesTheCommentThatCarriesItsName(t *testing.T) {
	thread := &commentThread{existing: `[{"id": 41, "body": "<!-- gavel-report -->\nthe default"}, {"id": 42, "body": "<!-- gavel-report:gavel-web -->\nold"}]`}

	upsertOver(t, thread, reportchecks.Report{Name: "gavel-web"})

	assert.Equal(t, http.MethodPatch, thread.method)
	assert.Equal(t, "/repos/octo/repo/issues/comments/42", thread.path)
}

func TestUpsertComment_TheDefaultCheckKeepsTheMarkerItAlwaysHad(t *testing.T) {
	for _, name := range []string{"", "gavel"} {
		thread := &commentThread{existing: `[{"id": 41, "body": "<!-- gavel-report:gavel-web -->\nother"}, {"id": 42, "body": "<!-- gavel-report -->\nold"}]`}

		upsertOver(t, thread, reportchecks.Report{Name: name})

		assert.Equal(t, "/repos/octo/repo/issues/comments/42", thread.path, name)
		assert.True(t, strings.HasPrefix(thread.body, "<!-- gavel-report -->\n"), thread.body)
	}
}

func TestUpsertComment_ANameCannotCloseTheMarkerEarly(t *testing.T) {
	thread := &commentThread{existing: `[]`}

	upsertOver(t, thread, reportchecks.Report{Name: "x --> <b>injected</b>"})

	first, _, _ := strings.Cut(thread.body, "\n")
	assert.Equal(t, 1, strings.Count(first, "-->"), first)
}

func TestUpsertCommentFindsTheCommentOnALaterPage(t *testing.T) {
	var method, calledPath string
	var pages []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet {
			page := request.URL.Query().Get("page")
			pages = append(pages, page)
			writer.WriteHeader(http.StatusOK)
			if page == "2" {
				writeBody(t, writer, `[{"id": 142, "body": "<!-- gavel-report -->\nold"}]`)
				return
			}
			others := make([]string, 0, 100)
			for range 100 {
				others = append(others, `{"id": 1, "body": "unrelated"}`)
			}
			writeBody(t, writer, "["+strings.Join(others, ",")+"]")
			return
		}
		method, calledPath = request.Method, request.URL.Path
		writer.WriteHeader(http.StatusOK)
		writeBody(t, writer, `{"id": 142}`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	require.NoError(t, publisher.UpsertComment(context.Background(), 7, reportchecks.Report{}))

	assert.Equal(t, []string{"1", "2"}, pages)
	assert.Equal(t, http.MethodPatch, method)
	assert.Equal(t, "/repos/octo/repo/issues/comments/142", calledPath)
}

func TestUpsertCommentErrorsWhenListingFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
		writeBody(t, writer, `{"message":"forbidden"}`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	err = publisher.UpsertComment(context.Background(), 7, reportchecks.Report{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "403")
}

func TestUpsertCommentErrorsOnMalformedList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writeBody(t, writer, `not json`)
	}))
	defer server.Close()

	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	require.Error(t, publisher.UpsertComment(context.Background(), 7, reportchecks.Report{}))
}

func TestPublishErrorsOnUnbuildableRequest(t *testing.T) {
	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: "://bad"})
	require.NoError(t, err)
	_, err = publisher.Publish(context.Background(), reportchecks.Report{Name: "gavel", HeadSHA: "abc"})
	require.Error(t, err)
}

type errReadCloser struct{}

func (errReadCloser) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (errReadCloser) Close() error             { return nil }

type errBodyTransport struct{}

func (errBodyTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: errReadCloser{}, Header: make(http.Header)}, nil
}

func TestPublishErrorsWhenResponseBodyUnreadable(t *testing.T) {
	client := &http.Client{Transport: errBodyTransport{}}
	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo"}, github.WithClient(client))
	require.NoError(t, err)
	_, err = publisher.Publish(context.Background(), reportchecks.Report{Name: "gavel", HeadSHA: "abc"})
	require.Error(t, err)
}

func TestNewPublisherRejectsInvalidConfig(t *testing.T) {
	_, err := github.NewPublisher(github.Config{Token: "secret", Repo: "noslash"})
	require.Error(t, err, "repo without owner/name must be rejected")

	_, err = github.NewPublisher(github.Config{Repo: "octo/repo"})
	assert.Error(t, err, "empty token must be rejected")
}

var _ reportchecks.Publisher = (*github.Publisher)(nil)

func annotationCounts(t *testing.T, annotationTotal int) []int {
	t.Helper()
	var counts []int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload struct {
			Output struct {
				Annotations []any `json:"annotations"`
			} `json:"output"`
		}
		readJSON(t, request, &payload)
		counts = append(counts, len(payload.Output.Annotations))
		writer.WriteHeader(http.StatusCreated)
		writeBody(t, writer, `{"id": 7, "html_url": "https://example.test/7"}`)
	}))
	defer server.Close()
	publisher, err := github.NewPublisher(github.Config{Token: "secret", Repo: "octo/repo", BaseURL: server.URL})
	require.NoError(t, err)
	findings := make([]reportchecks.Finding, annotationTotal)
	for index := range findings {
		findings[index] = reportchecks.Finding{Path: "a.go", Line: 1, Severity: "note", Message: "m"}
	}

	_, err = publisher.Publish(context.Background(), reportchecks.Report{Name: "gavel", HeadSHA: "head", Conclusion: reportchecks.ConclusionSuccess, Findings: findings})

	require.NoError(t, err)
	return counts
}

func TestPublishSendsASingleRequestWithoutAnnotations(t *testing.T) {
	assert.Equal(t, []int{0}, annotationCounts(t, 0))
}

func TestPublishFitsFiftyAnnotationsInTheCreateRequest(t *testing.T) {
	assert.Equal(t, []int{50}, annotationCounts(t, 50))
}

func TestPublishSplitsTheAnnotationsInBatchesOfFifty(t *testing.T) {
	assert.Equal(t, []int{50, 50, 1}, annotationCounts(t, 101))
}

func TestNewChecksPublisherValidatesTheCredentials(t *testing.T) {
	publisher, err := github.NewChecksPublisher("secret", "octo/repo")
	require.NoError(t, err)
	assert.NotNil(t, publisher)

	_, err = github.NewChecksPublisher("", "octo/repo")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "token is required")

	_, err = github.NewChecksPublisher("secret", "noslash")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "owner/name")
}

func writeBody(t *testing.T, writer http.ResponseWriter, body string) {
	t.Helper()
	_, err := writer.Write([]byte(body))
	assert.NoError(t, err)
}

func readJSON(t *testing.T, request *http.Request, target any) {
	t.Helper()
	rawBody, err := io.ReadAll(request.Body)
	assert.NoError(t, err)
	assert.NoError(t, json.Unmarshal(rawBody, target))
}

func TestNewChecksPublisherAtOnlyTakesAnAddressWhereTheTokenMayTravel(t *testing.T) {
	accepted := []string{"", "https://api.github.com", "https://github.example.com/api/v3/", "http://127.0.0.1:8080", "http://localhost:9000", "http://[::1]:9000"}
	for _, address := range accepted {
		_, err := github.NewChecksPublisherAt("secret", "octo/repo", address)
		require.NoError(t, err, address)
	}
	refused := []string{"http://api.github.com", "http://10.0.0.5:8080", "ftp://api.github.com", "api.github.com", "https://", "//api.github.com", "https://user:pass@api.github.com"}
	for _, address := range refused {
		_, err := github.NewChecksPublisherAt("secret", "octo/repo", address)
		require.Error(t, err, address)
		assert.Contains(t, err.Error(), "GITHUB_API_URL", address)
	}
}

func TestNewChecksPublisherAtSendsTheCheckToTheAddressGiven(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		path = request.URL.Path
		writeBody(t, writer, `{"id":7,"html_url":"http://127.0.0.1/check/7"}`)
	}))
	defer server.Close()
	publisher, err := github.NewChecksPublisherAt("secret", "octo/repo", server.URL)
	require.NoError(t, err)

	published, err := publisher.Publish(context.Background(), reportchecks.Report{Name: "gavel", HeadSHA: "abc"})

	require.NoError(t, err)
	assert.Equal(t, "/repos/octo/repo/check-runs", path)
	assert.Equal(t, int64(7), published.CheckRunID)
}
