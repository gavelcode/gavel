package gavelserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/runscope"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	gavelapi "github.com/usegavel/gavel/core/platform/infrastructure/gavelapi/gen"
	"github.com/usegavel/gavel/core/platform/wire"
)

const (
	finalizeRetries      = 2
	defaultFinalizePause = 500 * time.Millisecond
	projectsPerRequest   = 100
)

type Client struct {
	api           *gavelapi.ClientWithResponses
	token         string
	finalizePause time.Duration
	gavelspace    string
	evidenceLimit int
}

type Option func(*Client)

func WithFinalizePause(pause time.Duration) Option {
	return func(c *Client) { c.finalizePause = pause }
}

func WithEvidenceLimit(bytes int) Option {
	return func(c *Client) { c.evidenceLimit = bytes }
}

func WithGavelspace(name string) Option {
	return func(c *Client) { c.gavelspace = strings.TrimSpace(name) }
}

func (c *Client) gavelspaceOrNil() *string {
	if c.gavelspace == "" {
		return nil
	}
	return &c.gavelspace
}

func New(baseURL, token string, opts ...Option) (*Client, error) {
	serverURL := strings.TrimRight(baseURL, "/") + "/api/v1"
	api, err := gavelapi.NewClientWithResponses(serverURL, gavelapi.WithHTTPClient(&http.Client{Transport: hidingTheToken(onlyTheAPI{next: http.DefaultTransport}, token)}), gavelapi.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return nil
	}))
	if err != nil {
		return nil, fmt.Errorf("create api client: %w", err)
	}
	client := &Client{api: api, token: token, finalizePause: defaultFinalizePause, evidenceLimit: maxEvidenceBytes}
	for _, opt := range opts {
		opt(client)
	}
	return client, nil
}

func (c *Client) FindProject(ctx context.Context, projectKey string) (sendtoserver.ProjectInfo, error) {
	resp, err := c.api.GetProjectWithResponse(ctx, gavelapi.ProjectKey(projectKey))
	if err != nil {
		return sendtoserver.ProjectInfo{}, fmt.Errorf("request: %w", err)
	}
	missing, err := notThere(resp.StatusCode(), resp.HTTPResponse, resp.JSON404)
	if err != nil {
		return sendtoserver.ProjectInfo{}, fmt.Errorf("find project %s: %w", projectKey, err)
	}
	if missing {
		return sendtoserver.ProjectInfo{}, fmt.Errorf("project %s: status 404: %w", projectKey, sendtoserver.ErrProjectNotFound)
	}
	if resp.JSON200 == nil {
		return sendtoserver.ProjectInfo{}, c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden)
	}
	return sendtoserver.ProjectInfo{
		ID:            resp.JSON200.Id.String(),
		DefaultBranch: resp.JSON200.DefaultBranch,
		HasGate:       resp.JSON200.QualityGateDecided || len(resp.JSON200.QualityGateRules) > 0,
	}, nil
}

func (c *Client) CreateProject(ctx context.Context, key, name, targetPattern, defaultBranch string) (sendtoserver.ProjectInfo, error) {
	body := gavelapi.CreateProjectJSONRequestBody{
		Key:  key,
		Name: name,
	}
	if targetPattern != "" {
		body.TargetPattern = &targetPattern
	}
	if defaultBranch != "" {
		body.DefaultBranch = &defaultBranch
	}
	resp, err := c.api.CreateProjectWithResponse(ctx, body)
	if err != nil {
		return sendtoserver.ProjectInfo{}, fmt.Errorf("request: %w", err)
	}
	switch resp.StatusCode() {
	case http.StatusCreated:
	case http.StatusConflict:
		return sendtoserver.ProjectInfo{}, fmt.Errorf("status 409: %w", sendtoserver.ErrProjectAlreadyExists)
	default:
		return sendtoserver.ProjectInfo{}, c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden)
	}
	return c.FindProject(ctx, key)
}

func (c *Client) DeclareGavelspace(ctx context.Context, gavelspace string, projectKeys []string) error {
	for batch := range slices.Chunk(projectKeys, projectsPerRequest) {
		if err := c.declareBatch(ctx, gavelspace, batch); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) declareBatch(ctx context.Context, gavelspace string, projectKeys []string) error {
	resp, err := c.api.DeclareGavelspaceWithResponse(ctx, gavelspace, gavelapi.DeclareGavelspaceJSONRequestBody{ProjectKeys: projectKeys})
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	switch resp.StatusCode() {
	case http.StatusOK:
		return nil
	default:
		return c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden)
	}
}

func (c *Client) AdoptGate(ctx context.Context, projectKey string, gate sendtoserver.Gate) error {
	rules := make([]gavelapi.QualityGateRule, 0, len(gate.Rules))
	for _, rule := range gate.Rules {
		if err := ruleFits(rule); err != nil {
			return fmt.Errorf("adopt the gate: %w", err)
		}
		rules = append(rules, ruleToWire(rule))
	}
	resp, err := c.api.AdoptProjectQualityGateWithResponse(ctx, gavelapi.ProjectKey(projectKey), gavelapi.AdoptProjectQualityGateJSONRequestBody{Rules: rules})
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	switch resp.StatusCode() {
	case http.StatusCreated:
		return nil
	case http.StatusConflict:
		return fmt.Errorf("status 409: %w", sendtoserver.ErrGateAlreadySet)
	default:
		return c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden)
	}
}

func ruleToWire(rule sendtoserver.GateRule) gavelapi.QualityGateRule {
	out := gavelapi.QualityGateRule{Subtype: rule.Subtype}
	if rule.MinResolved != nil {
		minResolved := int32(*rule.MinResolved)
		out.MinResolved = &minResolved
	}
	out.MinDelta = rule.MinDelta
	strategy := gavelapi.QualityGateStrategy{Type: gavelapi.QualityGateStrategyType(rule.Strategy)}
	switch gavelapi.QualityGateStrategyType(rule.Strategy) {
	case gavelapi.CountBySeverity:
		strategy.CountBySeverity = &gavelapi.CountBySeverityStrategy{
			MaxError:   wire.Of(int32(rule.Thresholds["maxError"])),
			MaxWarning: wire.Of(int32(rule.Thresholds["maxWarning"])),
			MaxNote:    wire.Of(int32(rule.Thresholds["maxNote"])),
		}
	case gavelapi.ForbiddenList:
		strategy.ForbiddenList = &gavelapi.ForbiddenListStrategy{Forbidden: append([]string{}, rule.Forbidden...)}
	case gavelapi.MaxViolations:
		strategy.MaxViolations = &gavelapi.MaxViolationsStrategy{Max: wire.Of(int32(rule.Thresholds["max"]))}
	case gavelapi.MinPercentage:
		strategy.MinPercentage = &gavelapi.MinPercentageStrategy{Min: wire.Of(rule.Thresholds["min"])}
	case gavelapi.MinNewCodeCoverage:
		strategy.MinNewCodeCoverage = &gavelapi.MinNewCodeCoverageStrategy{Min: wire.Of(rule.Thresholds["min"])}
	}
	out.Strategy = strategy
	return out
}

type RefusalError struct {
	status            int
	reason            string
	missingPermission bool
	text              string
	cause             error
}

func (e RefusalError) Error() string { return e.text }

func (e RefusalError) Unwrap() error { return e.cause }

func (e RefusalError) Status() int { return e.status }

func (e RefusalError) Reason() string { return e.reason }

func (e RefusalError) MissingPermission() bool { return e.missingPermission }

func (c *Client) refusal(status int, body []byte, forbidden error) error {
	if status == http.StatusUnauthorized {
		return notAuthenticatedError{hadToken: c.token != "", said: problemText(body)}
	}
	problem := problemOf(body)
	refused := RefusalError{status: status, reason: problem.reason(), missingPermission: problem.MissingPermission}
	if status == http.StatusForbidden {
		refused.cause = forbidden
		refused.text = fmt.Sprintf("status 403%s: %s", problemText(body), forbidden)
		return refused
	}
	refused.text = fmt.Sprintf("status %d%s", status, problemText(body))
	return refused
}

type problemDocument struct {
	Title             string `json:"title"`
	Detail            string `json:"detail"`
	MissingPermission bool   `json:"missing_permission"`
}

func (p problemDocument) reason() string {
	if p.Detail != "" {
		return p.Detail
	}
	return p.Title
}

func problemOf(body []byte) problemDocument {
	var problem problemDocument
	if err := json.Unmarshal(body, &problem); err != nil {
		return problemDocument{}
	}
	return problem
}

func problemText(body []byte) string {
	var problem struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(body, &problem); err != nil {
		return ""
	}
	text := problem.Title
	if problem.Detail != "" {
		text += ": " + problem.Detail
	}
	if text == "" {
		return ""
	}
	return ": " + text
}

func scopeToWire(scope *sendtoserver.RunScope) *gavelapi.RunScope {
	if scope == nil {
		return nil
	}
	wire := &gavelapi.RunScope{Pattern: scope.Pattern}
	if len(scope.Excludes) > 0 {
		excludes := append([]string(nil), scope.Excludes...)
		wire.Excludes = &excludes
	}
	return wire
}

func scopeOf(wire *gavelapi.RunScope) *runscope.Scope {
	if wire == nil {
		return nil
	}
	scope := &runscope.Scope{Pattern: wire.Pattern}
	if wire.Excludes != nil {
		scope.Excludes = append([]string(nil), *wire.Excludes...)
	}
	return scope
}

func (c *Client) OpenCaseFile(ctx context.Context, projectID, commitSHA, branch string, startedAt time.Time, fresh bool, scope *sendtoserver.RunScope) (string, error) {
	parsedID, err := parseID(projectID)
	if err != nil {
		return "", err
	}
	body := gavelapi.CreateCaseFileJSONRequestBody{
		ProjectId:       parsedID,
		CommitSha:       commitSHA,
		Branch:          branch,
		StartedAt:       &startedAt,
		FreshEvaluation: &fresh,
		Scope:           scopeToWire(scope),
		Gavelspace:      c.gavelspaceOrNil(),
	}
	resp, err := c.api.CreateCaseFileWithResponse(ctx, body)
	if err != nil {
		return "", fmt.Errorf("request: %w", err)
	}
	if resp.JSON201 == nil {
		return "", c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden)
	}
	return resp.JSON201.CaseFileId.String(), nil
}

func (c *Client) IngestEvidence(ctx context.Context, caseFileID string, evidence evidencedto.Evidence) error {
	parsedID, err := parseID(caseFileID)
	if err != nil {
		return err
	}
	if err := evidenceFits(evidence); err != nil {
		return fmt.Errorf("send the evidence: %w", err)
	}
	for _, part := range evidenceParts(evidence, c.evidenceLimit) {
		body := gavelapi.IngestCaseFileEvidenceJSONRequestBody(EvidenceToWire(part))
		resp, err := c.api.IngestCaseFileEvidenceWithResponse(ctx, parsedID, body)
		if err != nil {
			return fmt.Errorf("request: %w", err)
		}
		if resp.JSON201 == nil {
			return c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden)
		}
	}
	return nil
}

func (c *Client) Finalize(ctx context.Context, caseFileID string, report sendtoserver.Report) (sendtoserver.Judgement, error) {
	parsedID, err := parseID(caseFileID)
	if err != nil {
		return sendtoserver.Judgement{}, err
	}
	body := gavelapi.FinalizeCaseFileJSONRequestBody{Tests: gavelapi.FinalizeCaseFileRequestTests(report.Tests)}
	if report.CoverageGap != "" {
		gap := gavelapi.FinalizeCaseFileRequestCoverageGap(report.CoverageGap)
		body.CoverageGap = &gap
	}
	if len(report.FailedTests) > 0 {
		failed := append([]string(nil), report.FailedTests...)
		body.FailedTests = &failed
	}
	if report.NewCodeGap {
		newCodeGap := true
		body.NewCodeGap = &newCodeGap
	}
	if len(report.NotLookedAt) > finalize.MaxNotLookedAt {
		return sendtoserver.Judgement{}, fmt.Errorf("the run did not look at %d places with accepted findings or violations and the server accepts at most %d: narrow the pattern of the project or take out of the run what Bazel leaves out", len(report.NotLookedAt), finalize.MaxNotLookedAt)
	}
	if len(report.NotLookedAt) > 0 {
		left := make([]gavelapi.NotLookedAt, 0, len(report.NotLookedAt))
		for _, each := range report.NotLookedAt {
			left = append(left, gavelapi.NotLookedAt{Source: each.Source, Place: each.Place})
		}
		body.NotLookedAt = &left
	}
	var failure error
	for attempt := 0; attempt <= finalizeRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return sendtoserver.Judgement{}, fmt.Errorf("wait to finalize again: %w", ctx.Err())
			case <-time.After(c.finalizePause):
			}
		}
		resp, err := c.api.FinalizeCaseFileWithResponse(ctx, parsedID, body)
		if err != nil {
			failure = fmt.Errorf("request: %w", err)
			continue
		}
		if resp.JSON200 != nil {
			return judgementOf(*resp.JSON200)
		}
		failure = c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden)
		crossed := attempt > 0 && resp.StatusCode() == http.StatusConflict
		if resp.StatusCode() < http.StatusInternalServerError && !crossed {
			return sendtoserver.Judgement{}, failure
		}
	}
	return sendtoserver.Judgement{}, failure
}

func stateOf(ruling gavelapi.Ruling) string {
	if ruling.State == nil {
		return ""
	}
	return *ruling.State
}

func judgementOf(finalized gavelapi.FinalizedCaseFile) (sendtoserver.Judgement, error) {
	if _, err := verdict.NewOutcome(string(finalized.Verdict.Outcome)); err != nil {
		return sendtoserver.Judgement{}, fmt.Errorf("the server judged the run %q, which this version of gavel does not know; update the CLI: %w", string(finalized.Verdict.Outcome), err)
	}
	var rulings []sendtoserver.Ruling
	if finalized.Verdict.Rulings != nil {
		for _, ruling := range *finalized.Verdict.Rulings {
			rulings = append(rulings, sendtoserver.Ruling{Subtype: ruling.Subtype, Passed: ruling.Passed, Detail: ruling.Detail, State: stateOf(ruling), FailedForWhatIsNew: ruling.FailedForWhatIsNew})
		}
	}
	return sendtoserver.Judgement{
		Verdict: sendtoserver.Verdict{
			Outcome:     string(finalized.Verdict.Outcome),
			Rulings:     rulings,
			EvaluatedAt: finalized.Verdict.EvaluatedAt,
		},
		Counters: sendtoserver.Counters{
			FindingsCount:   int(finalized.Counters.FindingsCount),
			CoveragePercent: finalized.Counters.CoveragePercent,
			HasTracking:     finalized.Counters.HasTracking,
			NewCount:        int(finalized.Counters.NewCount),
			ExistingCount:   int(finalized.Counters.ExistingCount),
			ResolvedCount:   int(finalized.Counters.ResolvedCount),
		},
	}, nil
}

func (c *Client) FetchBaseline(ctx context.Context, projectKey string) (*preparebaseline.RemoteBaseline, error) {
	resp, err := c.api.GetProjectBaselineWithResponse(ctx, gavelapi.ProjectKey(projectKey), &gavelapi.GetProjectBaselineParams{Gavelspace: c.gavelspaceOrNil()})
	if err != nil {
		return nil, fmt.Errorf("fetch baseline: %w", err)
	}
	if resp.StatusCode() == http.StatusConflict {
		return nil, fmt.Errorf("fetch baseline: %w", c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden))
	}
	missing, err := notThere(resp.StatusCode(), resp.HTTPResponse, resp.JSON404)
	if err != nil {
		return nil, fmt.Errorf("fetch baseline: %w", err)
	}
	if missing {
		return nil, fmt.Errorf("fetch baseline: status 404: %w", preparebaseline.ErrRemoteBaselineNotFound)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("fetch baseline: %w", c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden))
	}
	remote, err := BaselineFromWire(resp.JSON200)
	if err != nil {
		return nil, fmt.Errorf("fetch baseline: %w", err)
	}
	return remote, nil
}

func BaselineFromWire(payload *gavelapi.Baseline) (*preparebaseline.RemoteBaseline, error) {
	flagged := payload.ArchitectureKnown != nil && *payload.ArchitectureKnown
	fingerprints, err := filedBySubtype(payload)
	if err != nil {
		return nil, err
	}
	return &preparebaseline.RemoteBaseline{
		Fingerprints:        fingerprints,
		ArchViolationIDs:    payload.ArchitectureIds,
		ArchViolationsKnown: flagged || len(payload.ArchitectureIds) > 0,
		CoveragePercent:     payload.CoveragePercent,
		CoverageScope:       coverageScopeFrom(payload),
		CoverageHasFiles:    payload.CoverageHasFiles != nil && *payload.CoverageHasFiles,
		HasPrevious:         payload.HasPrevious,
		FindingOrigins:      findingOriginsFrom(payload.FindingOrigins),
		ViolationOrigins:    violationOriginsFrom(payload.ViolationOrigins),
	}, nil
}

func findingOriginsFrom(wire *map[string]gavelapi.FindingOrigin) map[string]preparebaseline.Origin {
	if wire == nil {
		return nil
	}
	origins := make(map[string]preparebaseline.Origin, len(*wire))
	for fingerprint, origin := range *wire {
		origins[fingerprint] = preparebaseline.Origin{Source: valueOf(origin.Source), Place: valueOf(origin.File)}
	}
	return origins
}

func violationOriginsFrom(wire *map[string]gavelapi.ViolationOrigin) map[string]preparebaseline.Origin {
	if wire == nil {
		return nil
	}
	origins := make(map[string]preparebaseline.Origin, len(*wire))
	for id, origin := range *wire {
		origins[id] = preparebaseline.Origin{Source: valueOf(origin.Source), Place: valueOf(origin.Directory)}
	}
	return origins
}

func valueOf(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

func filedBySubtype(payload *gavelapi.Baseline) (map[evidence.Subtype][]string, error) {
	if payload.FingerprintsBySubtype == nil {
		return map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: payload.Fingerprints}, nil
	}
	filed := make(map[evidence.Subtype][]string, len(*payload.FingerprintsBySubtype))
	for name, fingerprints := range *payload.FingerprintsBySubtype {
		subtype, err := evidence.NewSubtype(name)
		if err != nil {
			return nil, fmt.Errorf("read the subtype of the fingerprints: %w", err)
		}
		filed[subtype] = fingerprints
	}
	return filed, nil
}

func (c *Client) FilePleading(ctx context.Context, filing sendtoserver.PleadingFiling) error {
	if err := fits("pull request number", filing.Number); err != nil {
		return fmt.Errorf("file pleading: %w", err)
	}
	body := gavelapi.FileProjectPleadingJSONRequestBody{
		Number:       int32(filing.Number),
		Title:        filing.Title,
		Petitioner:   filing.Petitioner,
		SourceBranch: filing.SourceBranch,
		TargetBranch: filing.TargetBranch,
		CommitSha:    filing.CommitSHA,
		RunBranch:    filing.RunBranch,
	}
	resp, err := c.api.FileProjectPleadingWithResponse(ctx, gavelapi.ProjectKey(filing.Project), nil, body)
	if err != nil {
		return fmt.Errorf("file pleading: %w", err)
	}
	if resp.JSON201 == nil && resp.JSON200 == nil {
		return fmt.Errorf("file pleading: %w", c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden))
	}
	return nil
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
			wired := gavelapi.IngestFinding{
				Tool:        finding.Tool,
				RuleId:      finding.RuleID,
				Severity:    finding.Severity,
				FilePath:    finding.FilePath,
				Line:        int32(finding.Line),
				Message:     finding.Message,
				Fingerprint: finding.FingerprintID,
			}
			if finding.Provenance != "" {
				provenance := gavelapi.IngestFindingProvenance(finding.Provenance)
				wired.Provenance = &provenance
			}
			findings = append(findings, wired)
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
			TotalLines:   wire.Of(int32(input.Coverage.TotalLines)),
			CoveredLines: wire.Of(int32(input.Coverage.CoveredLines)),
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
		if len(input.Coverage.UntestedFiles) > 0 {
			files := append([]string(nil), input.Coverage.UntestedFiles...)
			cov.UntestedFiles = &files
		}
		out.Coverage = &cov
	}
	if input.NewCodeCoverage != nil {
		out.NewCodeCoverage = &gavelapi.IngestNewCodeCoverage{
			CoveredLines:   wire.Of(int32(input.NewCodeCoverage.CoveredLines)),
			CoverableLines: wire.Of(int32(input.NewCodeCoverage.CoverableLines)),
		}
		if len(input.NewCodeCoverage.UnmeasuredFiles) > 0 {
			files := append([]string(nil), input.NewCodeCoverage.UnmeasuredFiles...)
			out.NewCodeCoverage.UnmeasuredFiles = &files
		}
		if len(input.NewCodeCoverage.UncoveredFiles) > 0 {
			files := append([]string(nil), input.NewCodeCoverage.UncoveredFiles...)
			out.NewCodeCoverage.UncoveredFiles = &files
		}
	}
	if input.License != nil {
		dependencies := make([]gavelapi.IngestDependency, 0, len(input.License.Dependencies))
		for _, stated := range input.License.Dependencies {
			dependencies = append(dependencies, gavelapi.IngestDependency{Name: stated.Name, Version: stated.Version, License: stated.License})
		}
		out.License = &gavelapi.IngestLicense{Dependencies: dependencies}
	}
	if input.Architecture != nil {
		violations := make([]gavelapi.IngestViolation, 0, len(input.Architecture.Violations))
		for _, stated := range input.Architecture.Violations {
			violations = append(violations, gavelapi.IngestViolation{
				Rule:        stated.Rule,
				SourcePkg:   stated.SourcePkg,
				TargetPkg:   stated.TargetPkg,
				SourceLayer: textOrNil(stated.SourceLayer),
				TargetLayer: textOrNil(stated.TargetLayer),
				Message:     stated.Message,
			})
		}
		out.Architecture = &gavelapi.IngestArchitecture{Violations: violations}
	}
	if input.ToolExecution != nil {
		failures := make([]gavelapi.IngestToolFailure, 0, len(input.ToolExecution.Failures))
		for _, failed := range input.ToolExecution.Failures {
			failure := gavelapi.IngestToolFailure{Tool: failed.Tool, Reason: failed.Reason, Degraded: failed.Degraded}
			if failed.Provenance != "" {
				provenance := gavelapi.IngestToolFailureProvenance(failed.Provenance)
				failure.Provenance = &provenance
			}
			failures = append(failures, failure)
		}
		out.ToolExecution = &gavelapi.IngestToolExecution{Failures: failures}
	}
	return out
}

const maxRunsPerRequest = 200

func (c *Client) ListRuns(ctx context.Context, projectKey, branch string, limit int) ([]listserverruns.RunView, error) {
	if limit <= 0 {
		runs, _, err := c.listRunsPage(ctx, projectKey, branch, limit, nil)
		return runs, err
	}
	runs := make([]listserverruns.RunView, 0, min(limit, maxRunsPerRequest))
	var cursor *string
	for len(runs) < limit {
		page, next, err := c.listRunsPage(ctx, projectKey, branch, min(limit-len(runs), maxRunsPerRequest), cursor)
		if err != nil {
			return nil, err
		}
		runs = append(runs, page...)
		if len(page) == 0 || next == nil || *next == "" || (cursor != nil && *cursor == *next) {
			break
		}
		cursor = next
	}
	if len(runs) > limit {
		runs = runs[:limit]
	}
	return runs, nil
}

func (c *Client) DefaultBranch(ctx context.Context, projectKey string) (string, error) {
	resp, err := c.api.GetProjectWithResponse(ctx, gavelapi.ProjectKey(projectKey))
	if err != nil {
		return "", fmt.Errorf("get project %s: %w", projectKey, err)
	}
	missing, err := notThere(resp.StatusCode(), resp.HTTPResponse, resp.JSON404)
	if err != nil {
		return "", fmt.Errorf("get project %s: %w", projectKey, err)
	}
	if missing {
		return "", fmt.Errorf("get project %s: status 404: %w", projectKey, preparebaseline.ErrRemoteProjectNotFound)
	}
	if resp.JSON200 == nil {
		return "", fmt.Errorf("get project %s: %w", projectKey, c.refusal(resp.StatusCode(), resp.Body, listserverruns.ErrForbidden))
	}
	return resp.JSON200.DefaultBranch, nil
}

func (c *Client) listRunsPage(ctx context.Context, projectKey, branch string, limit int, cursor *string) ([]listserverruns.RunView, *string, error) {
	lim := gavelapi.Limit(limit)
	onlyState := true
	params := &gavelapi.ListProjectCaseFilesParams{Limit: &lim, Cursor: cursor, OnlyState: &onlyState}
	if branch != "" {
		params.Branch = &branch
	}
	resp, err := c.api.ListProjectCaseFilesWithResponse(ctx, gavelapi.ProjectKey(projectKey), params)
	if err != nil {
		return nil, nil, fmt.Errorf("list project casefiles: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, nil, fmt.Errorf("list project casefiles: %w", c.refusal(resp.StatusCode(), resp.Body, listserverruns.ErrForbidden))
	}
	runs := make([]listserverruns.RunView, 0, len(resp.JSON200.Items))
	for _, caseF := range resp.JSON200.Items {
		runs = append(runs, listserverruns.RunView{
			CommitSHA:        caseF.CommitSha,
			Branch:           caseF.Branch,
			CoveragePercent:  caseF.CoveragePercent,
			TotalFindings:    countOf(caseF.TotalFindings),
			NewFindings:      int(caseF.NewFindings),
			ResolvedFindings: int(caseF.ResolvedFindings),
			VerdictOutcome:   caseF.VerdictOutcome,
			JudgedByGate:     caseF.JudgedByGate,
			Scope:            scopeOf(caseF.Scope),
			CreatedAt:        caseF.CreatedAt,
		})
	}
	return runs, resp.JSON200.NextCursor, nil
}

func (c *Client) UploadSource(ctx context.Context, caseFileID string, files []sendtoserver.SourceFile) (sendtoserver.SourceUpload, error) {
	if len(files) == 0 {
		return sendtoserver.SourceUpload{}, nil
	}
	parsedID, err := parseID(caseFileID)
	if err != nil {
		return sendtoserver.SourceUpload{}, err
	}
	batches, leftOut := batchSources(files)
	upload := sendtoserver.SourceUpload{LeftOut: leftOut}
	for _, batch := range batches {
		if err := c.uploadBatch(ctx, parsedID, batch); err != nil {
			upload.Failed = append(upload.Failed, sendtoserver.SourceBatchFailure{Files: len(batch), Err: err})
		}
	}
	return upload, nil
}

func (c *Client) uploadBatch(ctx context.Context, caseFileID gavelapi.CaseFileID, files []sendtoserver.SourceFile) error {
	genFiles := make([]gavelapi.SourceFile, 0, len(files))
	for _, file := range files {
		genFiles = append(genFiles, gavelapi.SourceFile{Path: file.Path, Content: file.Content})
	}
	resp, err := c.api.UploadCaseFileSourceWithResponse(ctx, caseFileID, gavelapi.UploadCaseFileSourceJSONRequestBody{Files: genFiles})
	if err != nil {
		return fmt.Errorf("upload source: %w", err)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return fmt.Errorf("upload source: %w", c.refusal(resp.StatusCode(), resp.Body, sendtoserver.ErrForbidden))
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

func parseID(s string) (gavelapi.CaseFileID, error) {
	var id gavelapi.CaseFileID
	if err := id.UnmarshalText([]byte(s)); err != nil {
		return gavelapi.CaseFileID{}, fmt.Errorf("invalid id %q: %w", s, err)
	}
	return id, nil
}

func textOrNil(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

type notAuthenticatedError struct {
	hadToken bool
	said     string
}

func (e notAuthenticatedError) Error() string {
	if !e.hadToken {
		return "status 401" + e.said + ": no token was given: give one with GAVEL_TOKEN or --token"
	}
	return "status 401" + e.said + ": the server does not accept the token: it may be revoked, expired or of another server, or its owner or the organization is not active: give another one with GAVEL_TOKEN or --token"
}

func (e notAuthenticatedError) Is(target error) bool {
	return target == sendtoserver.ErrNotAuthenticated || target == listserverruns.ErrNotAuthenticated
}

func coverageScopeFrom(payload *gavelapi.Baseline) *preparebaseline.CoverageScope {
	if payload.CoverageScope == nil {
		return nil
	}
	scope := &preparebaseline.CoverageScope{Pattern: payload.CoverageScope.Pattern}
	if payload.CoverageScope.Excludes != nil {
		scope.Excludes = append(scope.Excludes, *payload.CoverageScope.Excludes...)
	}
	return scope
}

func countOf(count *int32) *int {
	if count == nil {
		return nil
	}
	widened := int(*count)
	return &widened
}
