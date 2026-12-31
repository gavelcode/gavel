package casefile

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/dossier"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/event"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type CaseFile struct {
	id           casefilevo.CaseFileID
	tenantID     tenant.TenantID
	projectID    projectvo.ProjectID
	commitSHA    casefilevo.CommitSHA
	branch       casefilevo.Branch
	startedAt    time.Time
	commitSeenAt time.Time
	evidences    []Evidence
	verdict      *verdict.Result
	changes      *changes.Changes
	absolute     bool
	scope        projectvo.Scope
	notLookedAt  []standing.Origin

	seenWithheld     bool
	coverageWithheld bool
	version          int
	events           []event.DomainEvent
}

type Option func(*CaseFile)

func Absolute() Option {
	return func(cf *CaseFile) { cf.absolute = true }
}

func WithWhatMayBecomeTheBaseline(whatWasSeen, coverage bool) Option {
	return func(cf *CaseFile) { cf.seenWithheld, cf.coverageWithheld = !whatWasSeen, !coverage }
}

func LookingAt(scope projectvo.Scope) Option {
	return func(cf *CaseFile) { cf.scope = scope }
}

func NotLookingAt(places []standing.Origin) Option {
	return func(cf *CaseFile) { cf.notLookedAt = append([]standing.Origin(nil), places...) }
}

func CommitFirstSeenAt(moment time.Time) Option {
	return func(cf *CaseFile) { cf.commitSeenAt = moment }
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
	caseFile.commitSeenAt = startedAt
	for _, opt := range opts {
		opt(&caseFile)
	}
	if caseFile.commitSeenAt.IsZero() || caseFile.commitSeenAt.After(caseFile.startedAt) {
		caseFile.commitSeenAt = caseFile.startedAt
	}
	return caseFile, nil
}

func ReconstituteCaseFile(caseFileID casefilevo.CaseFileID, tenantID tenant.TenantID, projectID projectvo.ProjectID, commitSHA casefilevo.CommitSHA, branch casefilevo.Branch, startedAt, commitSeenAt time.Time, evidences []Evidence, verdict *verdict.Result, found *changes.Changes, absolute bool, version int, opts ...Option) (CaseFile, error) {
	if caseFileID.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: caseFileID must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if tenantID.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: tenantID must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if projectID.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: projectID must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if err := validateCaseFileFields(commitSHA, branch, startedAt); err != nil {
		return CaseFile{}, err
	}
	if commitSeenAt.IsZero() {
		return CaseFile{}, fmt.Errorf("%w: commitSeenAt must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	if commitSeenAt.After(startedAt) {
		return CaseFile{}, fmt.Errorf("%w: the commit cannot be first seen after the run that saw it started", casefilevo.ErrInvalidCaseFile)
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
	reconstituted := CaseFile{
		id:           caseFileID,
		tenantID:     tenantID,
		projectID:    projectID,
		commitSHA:    commitSHA,
		branch:       branch,
		startedAt:    startedAt,
		commitSeenAt: commitSeenAt,
		evidences:    copyEvidences(evidences),
		verdict:      verdict,
		changes:      copyChanges(found),
		absolute:     absolute,
		version:      version,
	}
	for _, opt := range opts {
		opt(&reconstituted)
	}
	return reconstituted, nil
}

func validateCaseFileFields(commitSHA casefilevo.CommitSHA, branch casefilevo.Branch, startedAt time.Time) error {
	if commitSHA.IsZero() {
		return fmt.Errorf("%w: commit_sha must not be empty", casefilevo.ErrInvalidCaseFile)
	}
	if branch.IsZero() {
		return fmt.Errorf("%w: branch must not be empty", casefilevo.ErrInvalidCaseFile)
	}
	if startedAt.IsZero() {
		return fmt.Errorf("%w: started_at must not be zero", casefilevo.ErrInvalidCaseFile)
	}
	return nil
}

func (cf *CaseFile) AddEvidence(received Evidence, occurredAt time.Time) error {
	if cf.verdict != nil {
		return fmt.Errorf("%w: cannot add evidence after judgment", ErrAlreadyJudged)
	}
	for _, held := range cf.evidences {
		if held.ID().Equal(received.ID()) {
			if !held.SaysTheSameAs(received) {
				return fmt.Errorf("%w: %s", ErrEvidenceDiffers, received.ID())
			}
			return nil
		}
	}
	cf.evidences = append(cf.evidences, received)
	cf.events = append(cf.events, NewEvidenceCollected(cf.id, cf.projectID, received.Subtype(), received.Source(), occurredAt))
	return nil
}

func (cf *CaseFile) HoldsEvidence(evidenceID EvidenceID) bool {
	for _, held := range cf.evidences {
		if held.ID().Equal(evidenceID) {
			return true
		}
	}
	return false
}

func (cf *CaseFile) Judge(qualityGate qualitygate.Gate, circumstance circumstances.Circumstances, evaluatedAt time.Time) (verdict.Result, *comparison.Comparison, error) {
	if cf.verdict != nil {
		return verdict.Result{}, nil, fmt.Errorf("%w: cannot judge twice", ErrAlreadyJudged)
	}

	if len(cf.evidences) == 0 {
		return verdict.Result{}, nil, fmt.Errorf("%w: submit the evidence before finalizing", ErrNothingToJudge)
	}

	cf.notLookedAt = circumstance.NotLookedAt()
	held, err := cf.dossier()
	if err != nil {
		return verdict.Result{}, nil, fmt.Errorf("group evidence: %w", err)
	}
	compared, err := cf.comparisonFor(held, circumstance)
	if err != nil {
		return verdict.Result{}, nil, fmt.Errorf("compare with the standing: %w", err)
	}
	var found *changes.Changes
	judged := held
	if compared != nil {
		foundByComparing, err := changes.Found(*compared)
		if err != nil {
			return verdict.Result{}, nil, fmt.Errorf("changes since the standing: %w", err)
		}
		found = &foundByComparing
		judged, err = held.OnlyWhatIsNew(*compared)
		if err != nil {
			return verdict.Result{}, nil, fmt.Errorf("filter findings: %w", err)
		}
	}
	rulings := qualityGate.Evaluate(judged, compared, circumstance)

	result, err := verdict.Compose(rulings, evaluatedAt)
	if err != nil {
		return verdict.Result{}, nil, fmt.Errorf("compose verdict: %w", err)
	}
	cf.verdict = &result
	cf.changes = found
	cf.seenWithheld = !circumstance.WhatWasSeenMayBecomeTheBaseline()
	cf.coverageWithheld = !circumstance.CoverageMayBecomeTheBaseline()

	cf.emitVerdictEvents(result, rulings, evaluatedAt)

	return result, compared, nil
}

func (cf *CaseFile) ComparedWith(reference standing.Standing, circumstance circumstances.Circumstances) (comparison.Comparison, error) {
	held, err := cf.dossier()
	if err != nil {
		return comparison.Comparison{}, fmt.Errorf("group evidence: %w", err)
	}
	return cf.comparedWith(held, reference, circumstance)
}

func (cf *CaseFile) comparedWith(held dossier.Dossier, reference standing.Standing, circumstance circumstances.Circumstances) (comparison.Comparison, error) {
	observed, err := held.Standing()
	if err != nil {
		return comparison.Comparison{}, fmt.Errorf("observe the evidence: %w", err)
	}
	var doubts []comparison.Option
	if circumstance.PartOfTheProject() {
		doubts = append(doubts, comparison.OverPartOfTheProject())
	}
	return comparison.Between(reference, observed, doubts...), nil
}

func (cf *CaseFile) comparisonFor(held dossier.Dossier, circumstance circumstances.Circumstances) (*comparison.Comparison, error) {
	reference, compared := circumstance.Standing()
	if !compared || cf.absolute {
		return nil, nil
	}
	result, err := cf.comparedWith(held, reference, circumstance)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (cf *CaseFile) Observed() (standing.Standing, error) {
	held, err := cf.dossier()
	if err != nil {
		return standing.Standing{}, fmt.Errorf("group evidence: %w", err)
	}
	observed, err := held.Standing()
	if err != nil {
		return standing.Standing{}, fmt.Errorf("observe the evidence: %w", err)
	}
	return observed, nil
}

func (cf *CaseFile) Coverage() (coverage.Content, bool, error) {
	held, err := cf.dossier()
	if err != nil {
		return coverage.Content{}, false, fmt.Errorf("group evidence: %w", err)
	}
	content, found := held.Content(evidence.SubtypeCoverage)
	counted, isCoverage := content.(coverage.Content)
	if !found || !isCoverage || !counted.Measured() {
		return coverage.Content{}, false, nil
	}
	return counted, true, nil
}

func (cf *CaseFile) Findings() ([]finding.Finding, error) {
	held, err := cf.dossier()
	if err != nil {
		return nil, fmt.Errorf("group evidence: %w", err)
	}
	return held.Findings(), nil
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

func (cf *CaseFile) OfferToTheBaseline(files []standing.FileCoverage) (offer.Offer, bool, error) {
	judged, isJudged := cf.Verdict()
	if !isJudged {
		return offer.Offer{}, false, fmt.Errorf("%w: judge it before offering it to the baseline", ErrNotJudged)
	}
	if cf.absolute || !judged.AnalysisCompleted() || cf.seenWithheld {
		return offer.Offer{}, false, nil
	}
	observed, err := cf.Observed()
	if err != nil {
		return offer.Offer{}, false, fmt.Errorf("observe case file: %w", err)
	}
	_, measured := observed.Coverage().Percent()
	if cf.coverageWithheld || !measured {
		return offer.Of(judged, observed.WithCoverage(standing.Unmeasured()), cf.commitSeenAt).StartedAt(cf.startedAt), true, nil
	}
	covered, err := observed.Coverage().WithFiles(files)
	if err != nil {
		return offer.Offer{}, false, fmt.Errorf("coverage of the case file: %w", err)
	}
	return offer.Of(judged, observed.WithCoverage(covered), cf.commitSeenAt).StartedAt(cf.startedAt), true, nil
}

func (cf *CaseFile) WhatWasSeenMayBecomeTheBaseline() bool { return !cf.seenWithheld }
func (cf *CaseFile) CoverageMayBecomeTheBaseline() bool    { return !cf.coverageWithheld }

func (cf *CaseFile) ID() casefilevo.CaseFileID       { return cf.id }
func (cf *CaseFile) TenantID() tenant.TenantID       { return cf.tenantID }
func (cf *CaseFile) ProjectID() projectvo.ProjectID  { return cf.projectID }
func (cf *CaseFile) CommitSHA() casefilevo.CommitSHA { return cf.commitSHA }
func (cf *CaseFile) Branch() casefilevo.Branch       { return cf.branch }
func (cf *CaseFile) StartedAt() time.Time            { return cf.startedAt }
func (cf *CaseFile) CommitSeenAt() time.Time         { return cf.commitSeenAt }

func (cf *CaseFile) TakeSightingOfItsCommit(seenAt time.Time) {
	if !seenAt.IsZero() && seenAt.Before(cf.commitSeenAt) {
		cf.commitSeenAt = seenAt
	}
}

func (cf *CaseFile) dossier() (dossier.Dossier, error) {
	held := make([]dossier.Submission, 0, len(cf.evidences))
	for _, each := range cf.evidences {
		held = append(held, dossier.Submitted(each.Source(), each.Content()))
	}
	made, err := dossier.Of(held)
	if err != nil {
		return dossier.Dossier{}, fmt.Errorf("file the submissions of the case file: %w", err)
	}
	return made.LookingAt(cf.scope).NotLookingAt(cf.notLookedAt), nil
}

func (cf *CaseFile) Scope() (projectvo.Scope, bool) {
	return cf.scope, !cf.scope.Pattern().IsZero()
}

func (cf *CaseFile) NotLookedAt() []standing.Origin {
	return append([]standing.Origin(nil), cf.notLookedAt...)
}

func (cf *CaseFile) Evidences() []Evidence {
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

func (cf *CaseFile) FailedForWhatIsNew(ruling verdict.Ruling) bool {
	return verdict.RunOf(cf.absolute).FailedForWhatIsNew(ruling.FailedForWhatIsNew())
}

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

func copyEvidences(evidences []Evidence) []Evidence {
	if evidences == nil {
		return nil
	}
	copied := make([]Evidence, len(evidences))
	copy(copied, evidences)
	return copied
}
