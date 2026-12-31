package memory

import (
	"context"
	"fmt"
	"sync"
	"time"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ casefilerepo.CaseFileRepository = (*CaseFileRepository)(nil)

type CaseFileRepository struct {
	mu     sync.RWMutex
	byID   map[string]casefileagg.CaseFile
	opened map[string]time.Time
	order  map[string]int
	count  int
}

func NewCaseFileRepository() *CaseFileRepository {
	return &CaseFileRepository{
		byID:   make(map[string]casefileagg.CaseFile),
		opened: make(map[string]time.Time),
		order:  make(map[string]int),
	}
}

func (r *CaseFileRepository) Save(_ context.Context, toSave casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := toSave.ID().String()
	current, exists := r.byID[key]
	if toSave.Version() == 0 && exists {
		return casefileagg.ErrConcurrentUpdate
	}
	if toSave.Version() > 0 && (!exists || current.Version() != toSave.Version()) {
		return casefileagg.ErrConcurrentUpdate
	}
	if err := r.rejectTakenEvidence(toSave); err != nil {
		return err
	}
	next, err := advance(toSave)
	if err != nil {
		return fmt.Errorf("advance case file version: %w", err)
	}
	if toSave.Version() == 0 {
		r.opened[key] = time.Now().UTC()
		r.count++
		r.order[key] = r.count
	}
	r.byID[key] = next
	return nil
}

func (r *CaseFileRepository) rejectTakenEvidence(toSave casefileagg.CaseFile) error {
	for _, stored := range r.byID {
		if stored.ID().Equal(toSave.ID()) {
			continue
		}
		for _, held := range stored.Evidences() {
			for _, wanted := range toSave.Evidences() {
				if held.ID().Equal(wanted.ID()) {
					return fmt.Errorf("%w: %s", casefileagg.ErrEvidenceTaken, wanted.ID())
				}
			}
		}
	}
	return nil
}

func (r *CaseFileRepository) ReplaceEarlierRuns(_ context.Context, judged casefileagg.CaseFile) error {
	if _, isJudged := judged.Verdict(); !isJudged {
		return fmt.Errorf("%w: only a judged run replaces the earlier ones", casefileagg.ErrNotJudged)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	key := judged.ID().String()
	storedRun, stored := r.byID[key]
	if _, storedJudged := storedRun.Verdict(); !stored || !storedJudged {
		return fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, judged.ID())
	}
	winner := key
	for storedID, other := range r.byID {
		if isJudgedRunOfTheSameName(other, judged) && r.startedAfter(storedID, other, winner) {
			winner = storedID
		}
	}
	kept := r.byID[winner]
	for storedID, other := range r.byID {
		if storedID == winner || !isRunOfTheSameName(other, judged) {
			continue
		}
		kept.TakeSightingOfItsCommit(other.CommitSeenAt())
		if _, otherJudged := other.Verdict(); !otherJudged {
			continue
		}
		delete(r.byID, storedID)
		delete(r.opened, storedID)
		delete(r.order, storedID)
	}
	r.byID[winner] = kept
	return nil
}

func (r *CaseFileRepository) startedAfter(candidateID string, candidate casefileagg.CaseFile, holderID string) bool {
	holder := r.byID[holderID]
	if !candidate.StartedAt().Equal(holder.StartedAt()) {
		return candidate.StartedAt().After(holder.StartedAt())
	}
	return r.order[candidateID] > r.order[holderID]
}

func (r *CaseFileRepository) DeleteAbandonedRuns(_ context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, deadline casefilevo.AbandonmentDeadline) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for storedID, other := range r.byID {
		if !other.TenantID().Equal(tenantID) || !other.ProjectID().Equal(projectID) {
			continue
		}
		if _, judged := other.Verdict(); judged || !deadline.Passed(r.opened[storedID]) {
			continue
		}
		delete(r.byID, storedID)
		delete(r.opened, storedID)
		delete(r.order, storedID)
	}
	return nil
}

func isJudgedRunOfTheSameName(other, judged casefileagg.CaseFile) bool {
	if _, isJudged := other.Verdict(); !isJudged {
		return false
	}
	return isRunOfTheSameName(other, judged)
}

func isRunOfTheSameName(other, judged casefileagg.CaseFile) bool {
	return other.TenantID().Equal(judged.TenantID()) && other.ProjectID().Equal(judged.ProjectID()) &&
		other.CommitSHA() == judged.CommitSHA() && other.Branch() == judged.Branch() && other.IsAbsolute() == judged.IsAbsolute()
}

func advance(toSave casefileagg.CaseFile) (casefileagg.CaseFile, error) {
	var judged *verdict.Result
	if v, ok := toSave.Verdict(); ok {
		judged = &v
	}
	var found *changes.Changes
	if stored, compared := toSave.Changes(); compared {
		found = &stored
	}
	var looked []casefileagg.Option
	if scope, known := toSave.Scope(); known {
		looked = append(looked, casefileagg.LookingAt(scope))
	}
	looked = append(looked, casefileagg.NotLookingAt(toSave.NotLookedAt()))
	looked = append(looked, casefileagg.WithWhatMayBecomeTheBaseline(toSave.WhatWasSeenMayBecomeTheBaseline(), toSave.CoverageMayBecomeTheBaseline()))
	next, err := casefileagg.ReconstituteCaseFile(toSave.ID(), toSave.TenantID(), toSave.ProjectID(), toSave.CommitSHA(), toSave.Branch(),
		toSave.StartedAt(), toSave.CommitSeenAt(), toSave.Evidences(), judged, found, toSave.IsAbsolute(), toSave.Version()+1, looked...)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("reconstitute case file: %w", err)
	}
	return next, nil
}

func (r *CaseFileRepository) CommitSeenAt(_ context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, commitSHA casefilevo.CommitSHA, branch casefilevo.Branch) (time.Time, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var first time.Time
	var seen bool
	for _, stored := range r.byID {
		if !stored.TenantID().Equal(tenantID) || !stored.ProjectID().Equal(projectID) || stored.CommitSHA() != commitSHA || stored.Branch() != branch {
			continue
		}
		if !seen || stored.CommitSeenAt().Before(first) {
			first, seen = stored.CommitSeenAt(), true
		}
	}
	return first, seen, nil
}

func (r *CaseFileRepository) FindByID(_ context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cf, ok := r.byID[caseFileID.String()]
	if !ok || !cf.TenantID().Equal(tenantID) {
		return casefileagg.CaseFile{}, fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, caseFileID)
	}
	return cf, nil
}
