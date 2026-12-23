package gavelserver

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/platform/infrastructure/gavelapi/gen"
)

type Client struct {
	api   *gavelapi.ClientWithResponses
	token string
}

func New(baseURL, token string) (*Client, error) {
	serverURL := strings.TrimRight(baseURL, "/") + "/api/v1"
	api, err := gavelapi.NewClientWithResponses(serverURL, gavelapi.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return nil
	}))
	if err != nil {
		return nil, fmt.Errorf("create api client: %w", err)
	}
	return &Client{api: api, token: token}, nil
}

type ProjectDetail struct {
	ID            string
	Key           string
	Name          string
	DefaultBranch string
}

func (c *Client) FetchProject(ctx context.Context, projectKey string) (*ProjectDetail, error) {
	resp, err := c.api.GetProjectWithResponse(ctx, gavelapi.ProjectKey(projectKey))
	if err != nil {
		return nil, fmt.Errorf("fetch project: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("fetch project: status %d", resp.StatusCode())
	}
	p := resp.JSON200
	return &ProjectDetail{
		ID:            p.Id.String(),
		Key:           string(p.Key),
		Name:          p.Name,
		DefaultBranch: p.DefaultBranch,
	}, nil
}

func (c *Client) CreateProject(ctx context.Context, key, name, targetPattern string) (*ProjectDetail, error) {
	tp := targetPattern
	body := gavelapi.CreateProjectJSONRequestBody{
		Key:           key,
		Name:          name,
		TargetPattern: &tp,
	}
	resp, err := c.api.CreateProjectWithResponse(ctx, body)
	if err != nil {
		return nil, fmt.Errorf("create project: %w", err)
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("create project: status %d", resp.StatusCode())
	}
	return c.FetchProject(ctx, key)
}

func (c *Client) OpenCaseFile(ctx context.Context, projectID, commitSHA, branch string, freshEvaluation bool) (string, error) {
	fresh := freshEvaluation
	body := gavelapi.CreateCaseFileJSONRequestBody{
		ProjectId:       mustUUID(projectID),
		CommitSha:       commitSHA,
		Branch:          branch,
		FreshEvaluation: &fresh,
	}
	resp, err := c.api.CreateCaseFileWithResponse(ctx, nil, body)
	if err != nil {
		return "", fmt.Errorf("open case file: %w", err)
	}
	if resp.JSON201 == nil {
		return "", fmt.Errorf("open case file: status %d", resp.StatusCode())
	}
	return resp.JSON201.CaseFileId.String(), nil
}

func (c *Client) IngestCaseFileEvidence(ctx context.Context, caseFileID string, ev gavelapi.IngestEvidenceRequest) (string, error) {
	body := gavelapi.IngestCaseFileEvidenceJSONRequestBody(ev)
	resp, err := c.api.IngestCaseFileEvidenceWithResponse(ctx, mustUUID(caseFileID), body)
	if err != nil {
		return "", fmt.Errorf("ingest evidence: %w", err)
	}
	if resp.JSON201 == nil {
		return "", fmt.Errorf("ingest evidence: status %d", resp.StatusCode())
	}
	return resp.JSON201.EvidenceId.String(), nil
}

type SubmitResult struct {
	CaseFileID string
	Verdict    VerdictResult
	Counters   CountersResult
}

type VerdictResult struct {
	Outcome     string
	Rulings     []RulingResult
	EvaluatedAt time.Time
}

type RulingResult struct {
	Subtype string
	Passed  bool
	Detail  string
}

type CountersResult struct {
	FindingsCount   int
	CoveragePercent float64
	NewCount        int
	ExistingCount   int
	ResolvedCount   int
	HasTracking     bool
}

func (c *Client) FinalizeCaseFileWithVerdict(ctx context.Context, caseFileID string, verdict VerdictResult, counters CountersResult) (*SubmitResult, error) {
	outcome := gavelapi.VerdictOutcome(verdict.Outcome)
	rulings := make([]gavelapi.Ruling, 0, len(verdict.Rulings))
	for _, raw := range verdict.Rulings {
		rulings = append(rulings, gavelapi.Ruling{
			Subtype: raw.Subtype,
			Passed:  raw.Passed,
			Detail:  raw.Detail,
		})
	}
	body := gavelapi.FinalizeCaseFileJSONRequestBody{
		Verdict: gavelapi.Verdict{
			Outcome:     outcome,
			Rulings:     &rulings,
			EvaluatedAt: verdict.EvaluatedAt,
		},
		Counters: gavelapi.AnalysisCounters{
			FindingsCount:   int32(counters.FindingsCount),
			CoveragePercent: counters.CoveragePercent,
			NewCount:        int32(counters.NewCount),
			ExistingCount:   int32(counters.ExistingCount),
			ResolvedCount:   int32(counters.ResolvedCount),
			HasTracking:     counters.HasTracking,
		},
	}
	return c.finalizeCaseFileWithBody(ctx, caseFileID, body)
}

func (c *Client) finalizeCaseFileWithBody(ctx context.Context, caseFileID string, body gavelapi.FinalizeCaseFileJSONRequestBody) (*SubmitResult, error) {
	resp, err := c.api.FinalizeCaseFileWithResponse(ctx, mustUUID(caseFileID), body)
	if err != nil {
		return nil, fmt.Errorf("finalize: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("finalize: status %d", resp.StatusCode())
	}
	raw := resp.JSON200
	result := &SubmitResult{
		CaseFileID: raw.CaseFileId.String(),
		Verdict: VerdictResult{
			Outcome:     string(raw.Verdict.Outcome),
			EvaluatedAt: raw.Verdict.EvaluatedAt,
		},
		Counters: CountersResult{
			FindingsCount:   int(raw.Counters.FindingsCount),
			CoveragePercent: raw.Counters.CoveragePercent,
			NewCount:        int(raw.Counters.NewCount),
			ExistingCount:   int(raw.Counters.ExistingCount),
			ResolvedCount:   int(raw.Counters.ResolvedCount),
			HasTracking:     raw.Counters.HasTracking,
		},
	}
	if raw.Verdict.Rulings != nil {
		for _, rl := range *raw.Verdict.Rulings {
			result.Verdict.Rulings = append(result.Verdict.Rulings, RulingResult{
				Subtype: rl.Subtype,
				Passed:  rl.Passed,
				Detail:  rl.Detail,
			})
		}
	}
	return result, nil
}

type Baseline struct {
	Fingerprints     []string
	ArchViolationIDs []string

	ArchViolationsKnown bool
	HasPrevious         bool
}

func (c *Client) FetchBaseline(ctx context.Context, projectKey, branch string) (*Baseline, error) {
	params := &gavelapi.GetProjectBaselineParams{Branch: &branch}
	resp, err := c.api.GetProjectBaselineWithResponse(ctx, gavelapi.ProjectKey(projectKey), params)
	if err != nil {
		return nil, fmt.Errorf("fetch baseline: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("fetch baseline: status %d", resp.StatusCode())
	}
	payload := resp.JSON200
	flagged := payload.ArchitectureKnown != nil && *payload.ArchitectureKnown
	return &Baseline{
		Fingerprints:        payload.Fingerprints,
		ArchViolationIDs:    payload.ArchitectureIds,
		ArchViolationsKnown: flagged || len(payload.ArchitectureIds) > 0,
		HasPrevious:         payload.HasPrevious,
	}, nil
}

func (c *Client) FilePleading(ctx context.Context, projectKey string, number int, title, petitioner, sourceBranch, targetBranch, commitSHA string) (string, error) {
	body := gavelapi.FileProjectPleadingJSONRequestBody{
		Number:       int32(number),
		Title:        title,
		Petitioner:   petitioner,
		SourceBranch: sourceBranch,
		TargetBranch: targetBranch,
		CommitSha:    commitSHA,
	}
	resp, err := c.api.FileProjectPleadingWithResponse(ctx, gavelapi.ProjectKey(projectKey), nil, body)
	if err != nil {
		return "", fmt.Errorf("file pleading: %w", err)
	}
	if resp.JSON201 == nil {
		return "", fmt.Errorf("file pleading: status %d", resp.HTTPResponse.StatusCode)
	}
	return resp.JSON201.PleadingId.String(), nil
}

func EvidenceToWire(input evidencedto.Evidence) gavelapi.IngestEvidenceRequest {
	subtype := gavelapi.IngestEvidenceRequestSubtype(input.Subtype)
	out := gavelapi.IngestEvidenceRequest{
		Subtype:     subtype,
		Source:      input.Source,
		CollectedAt: input.CollectedAt,
	}
	if input.ID != "" {
		out.Id = &input.ID
	}
	if input.Findings != nil {
		findings := make([]gavelapi.IngestFinding, 0, len(input.Findings))
		for _, finding := range input.Findings {
			findings = append(findings, gavelapi.IngestFinding{
				Tool:        finding.Tool,
				RuleId:      finding.RuleID,
				Severity:    finding.Severity,
				FilePath:    finding.FilePath,
				Line:        int32(finding.Line),
				Message:     finding.Message,
				Fingerprint: finding.FingerprintID,
			})
		}
		out.Findings = &findings
	}
	if input.Coverage != nil {
		byLang := make([]gavelapi.IngestLanguageStats, 0, len(input.Coverage.ByLanguage))
		for _, l := range input.Coverage.ByLanguage {
			byLang = append(byLang, gavelapi.IngestLanguageStats{
				Language:     l.Language,
				TotalLines:   int32(l.TotalLines),
				CoveredLines: int32(l.CoveredLines),
			})
		}
		cov := gavelapi.IngestCoverage{
			TotalLines:   int32(input.Coverage.TotalLines),
			CoveredLines: int32(input.Coverage.CoveredLines),
			ByLanguage:   &byLang,
		}
		if len(input.Coverage.ByFile) > 0 {
			byFile := make([]gavelapi.IngestFileCoverage, 0, len(input.Coverage.ByFile))
			for _, fc := range input.Coverage.ByFile {
				byFile = append(byFile, gavelapi.IngestFileCoverage{
					FilePath:       fc.FilePath,
					CoveredLines:   toInt32Slice(fc.Covered),
					UncoveredLines: toInt32Slice(fc.Uncovered),
				})
			}
			cov.ByFile = &byFile
		}
		out.Coverage = &cov
	}
	if input.NewCodeCoverage != nil {
		out.NewCodeCoverage = &gavelapi.IngestNewCodeCoverage{
			CoveredLines:   int32(input.NewCodeCoverage.CoveredLines),
			CoverableLines: int32(input.NewCodeCoverage.CoverableLines),
		}
	}
	if input.Architecture != nil {
		violations := make([]gavelapi.IngestViolation, 0, len(input.Architecture.Violations))
		for _, v := range input.Architecture.Violations {
			violations = append(violations, gavelapi.IngestViolation{
				Rule:      v.Rule,
				SourcePkg: v.SourcePkg,
				TargetPkg: v.TargetPkg,
				Message:   v.Message,
			})
		}
		out.Architecture = &gavelapi.IngestArchitecture{Violations: violations}
	}
	return out
}

type TrendEntry struct {
	CommitSHA        string    `json:"commit_sha"`
	Branch           string    `json:"branch"`
	CoveragePercent  *float64  `json:"coverage_percent,omitempty"`
	TotalFindings    int       `json:"total_findings"`
	NewFindings      int       `json:"new_findings"`
	ResolvedFindings int       `json:"resolved_findings"`
	VerdictOutcome   string    `json:"verdict_outcome"`
	CreatedAt        time.Time `json:"created_at"`
}

func (c *Client) ListProjectCaseFiles(ctx context.Context, projectKey string, limit int) ([]TrendEntry, error) {
	lim := gavelapi.Limit(limit)
	params := &gavelapi.ListProjectCaseFilesParams{Limit: &lim}
	resp, err := c.api.ListProjectCaseFilesWithResponse(ctx, gavelapi.ProjectKey(projectKey), params)
	if err != nil {
		return nil, fmt.Errorf("list project casefiles: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("list project casefiles: status %d", resp.StatusCode())
	}
	entries := make([]TrendEntry, 0, len(resp.JSON200.Items))
	for _, caseF := range resp.JSON200.Items {
		entries = append(entries, TrendEntry{
			CommitSHA:        caseF.CommitSha,
			Branch:           caseF.Branch,
			CoveragePercent:  caseF.CoveragePercent,
			TotalFindings:    int(caseF.TotalFindings),
			NewFindings:      int(caseF.NewFindings),
			ResolvedFindings: int(caseF.ResolvedFindings),
			VerdictOutcome:   caseF.VerdictOutcome,
			CreatedAt:        caseF.CreatedAt,
		})
	}
	return entries, nil
}

type SourceFile struct {
	Path    string
	Content string
}

func (c *Client) UploadSource(ctx context.Context, projectKey, commitSHA string, files []SourceFile) error {
	if len(files) == 0 {
		return nil
	}
	genFiles := make([]gavelapi.SourceFile, 0, len(files))
	for _, finding := range files {
		genFiles = append(genFiles, gavelapi.SourceFile{
			Path:    finding.Path,
			Content: finding.Content,
		})
	}
	body := gavelapi.UploadProjectSourceJSONRequestBody{
		Commit: commitSHA,
		Files:  genFiles,
	}
	resp, err := c.api.UploadProjectSourceWithResponse(ctx, gavelapi.ProjectKey(projectKey), body)
	if err != nil {
		return fmt.Errorf("upload source: %w", err)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return fmt.Errorf("upload source: status %d", resp.StatusCode())
	}
	return nil
}

func toInt32Slice(ints []int) []int32 {
	out := make([]int32, len(ints))
	for i, v := range ints {
		out[i] = int32(v)
	}
	return out
}

func mustUUID(s string) gavelapi.CaseFileID {
	var id gavelapi.CaseFileID
	_ = id.UnmarshalText([]byte(s))
	return id
}
