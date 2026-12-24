package casefile

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/namedlist"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/event"
)

type CaseFile struct {
	id        casefilevo.CaseFileID
	tenantID  tenant.TenantID
	projectID projectvo.ProjectID
	commitSHA casefilevo.CommitSHA
	branch    casefilevo.Branch
	startedAt time.Time
	evidences []evidence.Evidence
	verdict   *verdict.Result
	changes   *changes.Changes
	absolute  bool
	version   int
	events    []event.DomainEvent
}

type Option func(*CaseFile)

func Absolute() Option {
	return func(cf *CaseFile) { cf.absolute = true }
}

func NewCaseFile(tenantID tenant.TenantID, projectID projectvo.ProjectID, commitSHA casefilevo.CommitSHA, branch casefilevo.Branch, startedAt, createdAt time.Time, opts ...Option) (CaseFile, error) {
	if tenantID.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: tenantID must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if projectID.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: projectID must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if err := validateCaseFileFields(commitSHA, branch, startedAt); err != nil {
		return CaseFile{}, err
	}
	if createdAt.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: createdAt must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if startedAt.After(createdAt) {
		startedAt = createdAt
	}
	caseFileID := casefilevo.NewCaseFileID(uuid.New())
	caseFile := CaseFile{
		id:        caseFileID,
		tenantID:  tenantID,
		projectID: projectID,
		commitSHA: commitSHA,
		branch:    branch,
		startedAt: startedAt,
		events:    []event.DomainEvent{NewCaseFileOpened(caseFileID, projectID, commitSHA, branch, createdAt)},
	}
	for _, opt := range opts {
		opt(&caseFile)
	}
	return caseFile, nil
}

func ReconstituteCaseFile(caseFileID casefilevo.CaseFileID, tenantID tenant.TenantID, projectID projectvo.ProjectID, commitSHA, branch string, startedAt time.Time, evidences []evidence.Evidence, verdict *verdict.Result, found *changes.Changes, absolute bool, version int) (CaseFile, error) {
	if caseFileID.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: caseFileID must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if tenantID.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: tenantID must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if projectID.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: projectID must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	commitSHAVO, err := casefilevo.NewCommitSHA(commitSHA)
	if err != nil {
		return CaseFile{}, fmt.Errorf("commit sha: %w", err)
	}
	branchVO, err := casefilevo.NewBranch(branch)
	if err != nil {
		return CaseFile{}, fmt.Errorf("branch: %w", err)
	}
	if err := validateCaseFileFields(commitSHAVO, branchVO, startedAt); err != nil {
		return CaseFile{}, err
	}
	if version < 1 {
		return CaseFile{}, fmt.Errorf("%w: a stored case file has a version of at least 1, got %d", casefilevo.ErrInvalidCaseFile, version)
	}
	if found != nil && verdict == nil {
		return CaseFile{}, fmt.Errorf("%w: a case file that is not judged has no changes", casefilevo.ErrInvalidCaseFile)
	}
	if found != nil && absolute {
		return CaseFile{}, fmt.Errorf("%w: an absolute case file is not compared, so it has no changes", casefilevo.ErrInvalidCaseFile)
	}
	return CaseFile{
		id:        caseFileID,
		tenantID:  tenantID,
		projectID: projectID,
		commitSHA: commitSHAVO,
		branch:    branchVO,
		startedAt: startedAt,
		evidences: copyEvidences(evidences),
		verdict:   verdict,
		changes:   copyChanges(found),
		absolute:  absolute,
		version:   version,
	}, nil
}

func validateCaseFileFields(commitSHA casefilevo.CommitSHA, branch casefilevo.Branch, startedAt time.Time) error {
	if commitSHA.IsZero() {
		return fmt.Errorf("%w: commitSHA must not be empty", casefilevo.ErrInvalidCaseFile)
	}
	if branch.IsZero() {
		return fmt.Errorf("%w: branch must not be empty", casefilevo.ErrInvalidCaseFile)
	}
	if startedAt.IsZero() {
		return fmt.Errorf("%w: startedAt must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	return nil
}

func (cf *CaseFile) AddEvidence(received evidence.Evidence, occurredAt time.Time) error {
	if cf.verdict != nil {
		return fmt.Errorf("%w: cannot add evidence after judgment", ErrAlreadyJudged)
	}
	for _, held := range cf.evidences {
		if held.ID().Equal(received.ID()) {
			return nil
		}
	}
	cf.evidences = append(cf.evidences, received)
	cf.events = append(cf.events, NewEvidenceCollected(cf.id, cf.projectID, received.Subtype(), received.Origin(), occurredAt))
	return nil
}

func (cf *CaseFile) Judge(qualityGate qualitygate.Gate, circumstance circumstances.Circumstances, evaluatedAt time.Time) (verdict.Result, *comparison.Comparison, error) {
	if cf.verdict != nil {
		return verdict.Result{}, nil, fmt.Errorf("%w: cannot judge twice", ErrAlreadyJudged)
	}

	grouped, err := cf.groupEvidenceBySubtype()
	if err != nil {
		return verdict.Result{}, nil, fmt.Errorf("group evidence: %w", err)
	}
	compared, err := cf.comparisonFor(circumstance)
	if err != nil {
		return verdict.Result{}, nil, fmt.Errorf("compare with the standing: %w", err)
	}
	var found *changes.Changes
	if compared != nil {
		foundByComparing, err := changes.Found(*compared)
		if err != nil {
			return verdict.Result{}, nil, fmt.Errorf("changes since the standing: %w", err)
		}
		found = &foundByComparing
	}
	if err := applyComparisonFilter(grouped, compared); err != nil {
		return verdict.Result{}, nil, fmt.Errorf("filter findings: %w", err)
	}
	rulings := cf.evaluateRules(qualityGate, grouped, compared, circumstance)
	rulings = append(rulings, cf.toolExecutionRuling(grouped))
	if result, known := circumstance.Tests(); known {
		rulings = append(rulings, testsRuling(result))
	}

	result, err := verdict.Compose(rulings, evaluatedAt)
	if err != nil {
		return verdict.Result{}, nil, fmt.Errorf("compose verdict: %w", err)
	}
	cf.verdict = &result
	cf.changes = found

	cf.emitVerdictEvents(result, rulings, evaluatedAt)

	return result, compared, nil
}

func (cf *CaseFile) ComparedWith(reference standing.Standing, circumstance circumstances.Circumstances) (comparison.Comparison, error) {
	observed, err := cf.Observed()
	if err != nil {
		return comparison.Comparison{}, err
	}
	grouped, err := cf.groupEvidenceBySubtype()
	if err != nil {
		return comparison.Comparison{}, fmt.Errorf("group evidence: %w", err)
	}
	var doubts []comparison.Option
	if circumstance.PartOfTheProject() {
		doubts = append(doubts, comparison.OverPartOfTheProject())
	}
	if len(toolExecutionFailures(grouped)) > 0 {
		doubts = append(doubts, comparison.OfAnIncompleteAnalysis())
	}
	return comparison.Between(reference, observed, cf.findings(), doubts...), nil
}

func (cf *CaseFile) comparisonFor(circumstance circumstances.Circumstances) (*comparison.Comparison, error) {
	reference, compared := circumstance.Standing()
	if !compared || cf.absolute {
		return nil, nil
	}
	result, err := cf.ComparedWith(reference, circumstance)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (cf *CaseFile) Observed() (standing.Standing, error) {
	grouped, err := cf.groupEvidenceBySubtype()
	if err != nil {
		return standing.Standing{}, fmt.Errorf("group evidence: %w", err)
	}
	violations := standing.UnknownViolations()
	if content, evaluated := grouped[evidence.SubtypeArchitecture].(architecture.Content); evaluated {
		ids := make([]string, 0, len(content.Violations()))
		for _, violation := range content.Violations() {
			ids = append(ids, violation.ID())
		}
		violations = standing.KnownViolations(ids)
	}
	observed := standing.Unmeasured()
	if content, measured := grouped[evidence.SubtypeCoverage].(coverage.Content); measured {
		percent, err := standing.NewCoverage(content.Percent(), nil)
		if err != nil {
			return standing.Standing{}, fmt.Errorf("observed coverage: %w", err)
		}
		observed = percent
	}
	return standing.New(cf.observedFindings(), violations, observed), nil
}

func (cf *CaseFile) observedFindings() standing.Findings {
	for _, held := range cf.evidences {
		if _, submitted := held.Content().(finding.Content); submitted {
			return standing.KnownFindings(fingerprintsOf(cf.findings()))
		}
	}
	return standing.UnknownFindings()
}

func (cf *CaseFile) Findings() []finding.Finding { return cf.findings() }

func (cf *CaseFile) findings() []finding.Finding {
	var distinct []finding.Finding
	seen := make(map[string]struct{})
	for _, held := range cf.evidences {
		content, ok := held.Content().(finding.Content)
		if !ok {
			continue
		}
		for _, found := range content.Findings() {
			fingerprint := found.ID().Value()
			if _, duplicate := seen[fingerprint]; duplicate {
				continue
			}
			seen[fingerprint] = struct{}{}
			distinct = append(distinct, found)
		}
	}
	return distinct
}

func fingerprintsOf(findings []finding.Finding) []string {
	values := make([]string, 0, len(findings))
	for _, found := range findings {
		values = append(values, found.ID().Value())
	}
	return values
}

func testsRuling(result casefilevo.TestResult) verdict.Ruling {
	switch result {
	case casefilevo.TestsFailed:
		return verdict.NewRuling(evidence.SubtypeTests, false, "tests failed")
	case casefilevo.TestsIncomplete:
		return verdict.NewRuling(evidence.SubtypeTests, false, "tests could not be fully run (the Bazel run did not complete)")
	case casefilevo.TestsPassed:
	}
	return verdict.NewRuling(evidence.SubtypeTests, true, "")
}

func (cf *CaseFile) toolExecutionRuling(grouped map[evidence.Subtype]evidence.Content) verdict.Ruling {
	var hard, degraded []toolexecution.Failure
	for _, failed := range toolExecutionFailures(grouped) {
		if failed.Degraded() {
			degraded = append(degraded, failed)
		} else {
			hard = append(hard, failed)
		}
	}
	if len(hard) > 0 {
		return verdict.NewRuling(evidence.SubtypeToolExecution, false, toolExecutionReasons(hard))
	}
	if len(degraded) > 0 {
		return verdict.NewRuling(evidence.SubtypeToolExecution, true, "incomplete analysis — "+toolExecutionReasons(degraded))
	}
	return verdict.NewRuling(evidence.SubtypeToolExecution, true, "")
}

const maxNamedFailures = 3

func toolExecutionReasons(failures []toolexecution.Failure) string {
	reasons := make([]string, 0, len(failures))
	for _, failed := range failures {
		tool := failed.Tool()
		if failed.Provenance().IsBridge() {
			tool += " (bridge)"
		}
		reasons = append(reasons, fmt.Sprintf("%s: %s", tool, failed.Reason()))
	}
	return namedlist.New(reasons).Distinct().Summary(maxNamedFailures, "; ")
}

func toolExecutionFailures(grouped map[evidence.Subtype]evidence.Content) []toolexecution.Failure {
	content, ok := grouped[evidence.SubtypeToolExecution]
	if !ok {
		return nil
	}
	executions, ok := content.(toolexecution.Content)
	if !ok {
		return nil
	}
	return executions.Failures()
}

func (cf *CaseFile) groupEvidenceBySubtype() (map[evidence.Subtype]evidence.Content, error) {
	grouped := make(map[evidence.Subtype]evidence.Content)
	for _, currentEvidence := range cf.evidences {
		sub := currentEvidence.Subtype()
		existing, ok := grouped[sub]
		if !ok {
			grouped[sub] = currentEvidence.Content()
			continue
		}
		merged, err := existing.Merge(currentEvidence.Content())
		if err != nil {
			return nil, fmt.Errorf("merge %s evidence: %w", sub, err)
		}
		grouped[sub] = merged
	}
	return grouped, nil
}

func applyComparisonFilter(grouped map[evidence.Subtype]evidence.Content, compared *comparison.Comparison) error {
	if compared == nil {
		return nil
	}
	for sub, content := range grouped {
		switch typed := content.(type) {
		case finding.Content:
			filtered, err := filterToNewFindings(sub, typed, compared)
			if err != nil {
				return err
			}
			grouped[sub] = filtered
		case architecture.Content:
			filtered, err := filterToNewViolations(typed, compared)
			if err != nil {
				return err
			}
			grouped[sub] = filtered
		}
	}
	return nil
}

func filterToNewViolations(content architecture.Content, compared *comparison.Comparison) (evidence.Content, error) {
	var filtered []architecture.Violation
	for _, violation := range content.Violations() {
		if compared.ViolationIsNew(violation.ID()) {
			filtered = append(filtered, violation)
		}
	}
	narrowed, err := architecture.NewContent(filtered)
	if err != nil {
		return nil, fmt.Errorf("new architecture content: %w", err)
	}
	return narrowed, nil
}

func filterToNewFindings(sub evidence.Subtype, fc finding.Content, compared *comparison.Comparison) (evidence.Content, error) {
	var filtered []finding.Finding
	for _, f := range fc.Findings() {
		if compared.FindingIsNew(f.ID()) {
			filtered = append(filtered, f)
		}
	}
	content, err := finding.NewContent(sub, filtered)
	if err != nil {
		return nil, fmt.Errorf("new %s content: %w", sub, err)
	}
	return content, nil
}

func (cf *CaseFile) evaluateRules(gate qualitygate.Gate, grouped map[evidence.Subtype]evidence.Content, compared *comparison.Comparison, circumstance circumstances.Circumstances) []verdict.Ruling {
	rules := gate.Rules()
	rulings := make([]verdict.Ruling, 0, len(rules))

	for _, rule := range rules {
		if reason, unmeasured := unmeasuredReasonFor(circumstance, rule.Subtype()); unmeasured {
			rulings = append(rulings, verdict.NewRuling(rule.Subtype(), false, "coverage was not measured: "+string(reason)))
			continue
		}
		content, hasEvidence := grouped[rule.Subtype()]
		if !hasEvidence && circumstance.OnlyOnTheEvidenceAtHand() {
			rulings = append(rulings, verdict.NotEvaluated(rule.Subtype()))
			continue
		}
		if !hasEvidence {
			rulings = append(rulings, verdict.NewRuling(rule.Subtype(), false, "no "+rule.Subtype().String()+" evidence was submitted"))
			continue
		}
		outcome := rule.Strategy().Evaluate(content)
		absolutePassed := outcome.Passed()
		absoluteDetail := outcome.Detail()
		conditions := outcome.Conditions()

		comparedPassed, comparedDetail, comparedConditions := evaluateComparison(rule, compared)

		passed := absolutePassed && comparedPassed
		detail := combineDetails(absoluteDetail, comparedDetail)

		rulings = append(rulings, verdict.NewRuling(rule.Subtype(), passed, detail, append(conditions, comparedConditions...)...))
	}

	return rulings
}

func unmeasuredReasonFor(circumstance circumstances.Circumstances, subtype evidence.Subtype) (casefilevo.CoverageGapReason, bool) {
	if reason, gap := circumstance.CoverageGap(); gap && (subtype == evidence.SubtypeCoverage || subtype == evidence.SubtypeNewCodeCoverage) {
		return reason, true
	}
	if subtype == evidence.SubtypeNewCodeCoverage {
		return circumstance.NewCodeGap()
	}
	return "", false
}

func evaluateComparison(rule qualitygate.Rule, compared *comparison.Comparison) (bool, string, []verdict.Condition) {
	if compared == nil {
		return true, "", nil
	}

	passed := true
	detail := ""
	var conditions []verdict.Condition

	if minimum := rule.MinResolved(); minimum != nil && compared.JudgesResolution() {
		resolved := compared.Resolved(rule.Subtype())
		condition := verdict.AtLeast("resolved", float64(resolved), float64(*minimum), verdict.UnitCount)
		conditions = append(conditions, condition)
		if !condition.Passed() {
			passed = false
			detail = fmt.Sprintf("resolved %d (min %d)", resolved, *minimum)
		}
	}

	if minDelta := rule.MinDelta(); minDelta != nil {
		if actual, measured := compared.CoverageChange(); measured {
			condition := verdict.AtLeast("coverage change", actual, *minDelta, verdict.UnitPercent)
			conditions = append(conditions, condition)
			if !condition.Passed() {
				passed = false
				detail = combineDetails(detail, fmt.Sprintf("coverage delta %.1f%% (min %.1f%%)", actual, *minDelta))
			}
		}
	}

	return passed, detail, conditions
}

func combineDetails(absolute, delta string) string {
	if absolute == "" && delta == "" {
		return ""
	}
	if absolute == "" {
		return delta
	}
	if delta == "" {
		return absolute
	}
	return absolute + "; " + delta
}

func (cf *CaseFile) emitVerdictEvents(result verdict.Result, rulings []verdict.Ruling, occurredAt time.Time) {
	cf.events = append(cf.events, NewVerdictRendered(cf.id, cf.projectID, result.Outcome(), occurredAt))

	if result.Outcome() == verdict.OutcomeFail {
		cf.events = append(cf.events, NewQualityGateFailed(cf.id, cf.projectID, collectFailingSubtypes(rulings), occurredAt))
	}
}

func collectFailingSubtypes(rulings []verdict.Ruling) []evidence.Subtype {
	var subtypes []evidence.Subtype
	for _, r := range rulings {
		if !r.Passed() {
			subtypes = append(subtypes, r.Subtype())
		}
	}
	return subtypes
}

func (cf *CaseFile) ID() casefilevo.CaseFileID       { return cf.id }
func (cf *CaseFile) TenantID() tenant.TenantID       { return cf.tenantID }
func (cf *CaseFile) ProjectID() projectvo.ProjectID  { return cf.projectID }
func (cf *CaseFile) CommitSHA() casefilevo.CommitSHA { return cf.commitSHA }
func (cf *CaseFile) Branch() casefilevo.Branch       { return cf.branch }
func (cf *CaseFile) StartedAt() time.Time            { return cf.startedAt }

func (cf *CaseFile) Evidences() []evidence.Evidence {
	return copyEvidences(cf.evidences)
}

func (cf *CaseFile) Verdict() (verdict.Result, bool) {
	if cf.verdict == nil {
		return verdict.Result{}, false
	}
	return *cf.verdict, true
}

func (cf *CaseFile) Changes() (changes.Changes, bool) {
	if cf.changes == nil {
		return changes.Changes{}, false
	}
	return *cf.changes, true
}

func (cf *CaseFile) Version() int { return cf.version }

func (cf *CaseFile) IsAbsolute() bool { return cf.absolute }

func (cf *CaseFile) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(cf.events))
	copy(copied, cf.events)
	return copied
}

func (cf *CaseFile) ClearEvents() {
	cf.events = nil
}

func copyChanges(found *changes.Changes) *changes.Changes {
	if found == nil {
		return nil
	}
	copied := *found
	return &copied
}

func copyEvidences(evidences []evidence.Evidence) []evidence.Evidence {
	if evidences == nil {
		return nil
	}
	copied := make([]evidence.Evidence, len(evidences))
	copy(copied, evidences)
	return copied
}
