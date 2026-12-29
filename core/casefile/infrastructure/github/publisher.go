package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
)

const (
	defaultBaseURL    = "https://api.github.com"
	apiVersion        = "2022-11-28"
	statusCompleted   = "completed"
	ownerRepoParts    = 2
	acceptContentType = "application/vnd.github+json"
	jsonContentType   = "application/json"
	requestTimeout    = 30 * time.Second
	commentMarker     = "<!-- gavel-report -->"
	defaultCheckName  = "gavel"

	maxAnnotationsPerRequest = 50
	commentsPerPage          = 100
)

var (
	errEmptyToken  = errors.New("github: token is required")
	errInvalidRepo = errors.New("github: repo must be in owner/name form")

	errUntrustedAPIURL = errors.New("github: the address of the API is not one the token may be sent to")
)

type Config struct {
	Token   string
	Repo    string
	BaseURL string
}

type Publisher struct {
	client  *http.Client
	token   string
	owner   string
	repo    string
	baseURL string
}

type Option func(*Publisher)

func WithClient(client *http.Client) Option {
	return func(publisher *Publisher) { publisher.client = client }
}

func NewPublisher(config Config, options ...Option) (*Publisher, error) {
	if config.Token == "" {
		return nil, errEmptyToken
	}
	segments := strings.SplitN(config.Repo, "/", ownerRepoParts)
	if len(segments) != ownerRepoParts || segments[0] == "" || segments[1] == "" {
		return nil, fmt.Errorf("%w: %q", errInvalidRepo, config.Repo)
	}
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	publisher := &Publisher{
		client:  &http.Client{Timeout: requestTimeout},
		token:   config.Token,
		owner:   segments[0],
		repo:    segments[1],
		baseURL: strings.TrimRight(baseURL, "/"),
	}
	for _, option := range options {
		option(publisher)
	}
	return publisher, nil
}

func NewChecksPublisher(token, repo string) (reportchecks.Publisher, error) {
	return NewChecksPublisherAt(token, repo, "")
}

func NewChecksPublisherAt(token, repo, apiURL string) (reportchecks.Publisher, error) {
	if err := checkAPIURL(apiURL); err != nil {
		return nil, err
	}
	return NewPublisher(Config{Token: token, Repo: repo, BaseURL: apiURL})
}

func checkAPIURL(apiURL string) error {
	if apiURL == "" {
		return nil
	}
	parsed, err := url.Parse(apiURL)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return fmt.Errorf("%w: GITHUB_API_URL %q is not an address", errUntrustedAPIURL, apiURL)
	}
	if parsed.Scheme == "https" || (parsed.Scheme == "http" && isLoopback(parsed.Hostname())) {
		return nil
	}
	return fmt.Errorf("%w: GITHUB_API_URL %q must be https, or http on this machine, since the token travels there", errUntrustedAPIURL, apiURL)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	address, err := netip.ParseAddr(host)
	return err == nil && address.IsLoopback()
}

func (p *Publisher) Publish(ctx context.Context, report reportchecks.Report) (reportchecks.Published, error) {
	checkRun := checkRunOf(report)
	batches := batchAnnotations(checkRun.annotations, maxAnnotationsPerRequest)

	var firstBatch []annotationData
	if len(batches) > 0 {
		firstBatch = batches[0]
	}

	created, err := p.create(ctx, checkRun, firstBatch)
	if err != nil {
		return reportchecks.Published{}, err
	}

	for _, batch := range remainingBatches(batches) {
		if err := p.update(ctx, created.CheckRunID, checkRun, batch); err != nil {
			return reportchecks.Published{}, err
		}
	}
	return created, nil
}

func batchAnnotations(annotations []annotationData, maxPerBatch int) [][]annotationData {
	if len(annotations) == 0 || maxPerBatch <= 0 {
		return nil
	}
	var batches [][]annotationData
	for start := 0; start < len(annotations); start += maxPerBatch {
		end := min(start+maxPerBatch, len(annotations))
		batches = append(batches, annotations[start:end])
	}
	return batches
}

func remainingBatches(batches [][]annotationData) [][]annotationData {
	if len(batches) <= 1 {
		return nil
	}
	return batches[1:]
}

func (p *Publisher) create(ctx context.Context, checkRun checkRun, annotations []annotationData) (reportchecks.Published, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/check-runs", p.baseURL, p.owner, p.repo)
	payload := checkRunPayload{
		Name:       checkRun.name,
		HeadSHA:    checkRun.headSHA,
		Status:     statusCompleted,
		Conclusion: checkRun.conclusion,
		Output:     buildOutput(checkRun, annotations),
	}
	decoded, err := p.send(ctx, http.MethodPost, endpoint, payload)
	if err != nil {
		return reportchecks.Published{}, err
	}
	return reportchecks.Published{CheckRunID: decoded.ID, URL: decoded.HTMLURL}, nil
}

func (p *Publisher) update(ctx context.Context, checkRunID int64, checkRun checkRun, annotations []annotationData) error {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/check-runs/%d", p.baseURL, p.owner, p.repo, checkRunID)
	payload := updatePayload{Output: buildOutput(checkRun, annotations)}
	_, err := p.send(ctx, http.MethodPatch, endpoint, payload)
	return err
}

func (p *Publisher) send(ctx context.Context, method, endpoint string, payload any) (checkRunResponse, error) {
	bodyBytes, err := p.request(ctx, method, endpoint, payload)
	if err != nil {
		return checkRunResponse{}, err
	}
	var decoded checkRunResponse
	if err := json.Unmarshal(bodyBytes, &decoded); err != nil {
		return checkRunResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return decoded, nil
}

func (p *Publisher) request(ctx context.Context, method, endpoint string, payload any) (body []byte, err error) {
	var reader io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal payload: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+p.token)
	request.Header.Set("Accept", acceptContentType)
	request.Header.Set("X-GitHub-Api-Version", apiVersion)
	if payload != nil {
		request.Header.Set("Content-Type", jsonContentType)
	}

	response, err := p.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call github: %w", err)
	}
	defer closeBody(response.Body, &err)

	bodyBytes, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if !isSuccessStatus(response.StatusCode) {
		return nil, fmt.Errorf("github %s %s: status %d: %s",
			method, endpoint, response.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}
	return bodyBytes, nil
}

func (p *Publisher) UpsertComment(ctx context.Context, prNumber int, report reportchecks.Report) error {
	marker := markerOf(report.Name)
	fullBody := marker + "\n" + summaryOf(report, maxCommentBytes-len(marker)-1)
	existing, err := p.findComment(ctx, prNumber, marker)
	if err != nil {
		return err
	}
	if existing > 0 {
		endpoint := fmt.Sprintf("%s/repos/%s/%s/issues/comments/%d", p.baseURL, p.owner, p.repo, existing)
		_, err := p.request(ctx, http.MethodPatch, endpoint, commentPayload{Body: fullBody})
		return err
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments", p.baseURL, p.owner, p.repo, prNumber)
	_, err = p.request(ctx, http.MethodPost, endpoint, commentPayload{Body: fullBody})
	return err
}

func (p *Publisher) findComment(ctx context.Context, prNumber int, marker string) (int64, error) {
	for page := 1; ; page++ {
		endpoint := fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments?per_page=%d&page=%d", p.baseURL, p.owner, p.repo, prNumber, commentsPerPage, page)
		bodyBytes, err := p.request(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return 0, err
		}
		var comments []commentResponse
		if err := json.Unmarshal(bodyBytes, &comments); err != nil {
			return 0, fmt.Errorf("decode comments: %w", err)
		}
		for _, comment := range comments {
			if strings.Contains(comment.Body, marker) {
				return comment.ID, nil
			}
		}
		if len(comments) < commentsPerPage {
			return 0, nil
		}
	}
}

func closeBody(body io.Closer, err *error) {
	if closeErr := body.Close(); closeErr != nil && *err == nil {
		*err = fmt.Errorf("close response: %w", closeErr)
	}
}

func isSuccessStatus(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

func buildOutput(checkRun checkRun, annotations []annotationData) outputData {
	return outputData{Title: checkRun.title, Summary: checkRun.summary, Annotations: annotations}
}

type checkRunPayload struct {
	Name       string     `json:"name"`
	HeadSHA    string     `json:"head_sha"`
	Status     string     `json:"status"`
	Conclusion string     `json:"conclusion"`
	Output     outputData `json:"output"`
}

type updatePayload struct {
	Output outputData `json:"output"`
}

type outputData struct {
	Title       string           `json:"title"`
	Summary     string           `json:"summary"`
	Annotations []annotationData `json:"annotations,omitempty"`
}

type annotationData struct {
	Path            string `json:"path"`
	StartLine       int    `json:"start_line"`
	EndLine         int    `json:"end_line"`
	AnnotationLevel string `json:"annotation_level"`
	Title           string `json:"title,omitempty"`
	Message         string `json:"message"`
}

type checkRunResponse struct {
	ID      int64  `json:"id"`
	HTMLURL string `json:"html_url"`
}

type commentPayload struct {
	Body string `json:"body"`
}

type commentResponse struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
}

func markerOf(checkName string) string {
	if checkName == "" || checkName == defaultCheckName {
		return commentMarker
	}
	return "<!-- gavel-report:" + url.PathEscape(checkName) + " -->"
}
