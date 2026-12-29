package finalize

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func (h *Handler) loadReference(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, referenceBranches []casefilevo.Branch) (standing.Standing, error) {
	found, ok, err := services.FirstBaselineOf(ctx, h.baselines, tenantID, projectID, referenceBranches)
	if err != nil {
		return standing.Standing{}, fmt.Errorf("load reference baseline: %w", err)
	}
	if !ok {
		return standing.Standing{}, nil
	}
	return found.Standing(), nil
}

func deltaOf(compared comparison.Comparison, reference standing.Standing) Delta {
	fingerprints := compared.Fingerprints()
	previous := reference.Coverage()

	var previousPercent *float64
	if percent, measured := previous.Percent(); measured {
		previousPercent = &percent
	}

	delta := Delta{
		NewCount:            fingerprints.NewCount(),
		FixedCount:          fingerprints.ResolvedCount(),
		WhyFixedUnknown:     compared.WhyResolvedAreUnknown(),
		ExistingCount:       fingerprints.ExistingCount(),
		NewFingerprints:     fingerprints.NewIdentifiers(),
		HasPrevious:         compared.HasPrevious(),
		HasPreviousFindings: compared.HasPreviousFindings(),

		PreviousCoveragePercent: previousPercent,
	}
	if !compared.MeasuredOverAnotherScope() {
		delta.PreviousFileCoverage = toEvidenceFileCoverage(previous.Files())
		delta.BaselineHasFiles = previous.HasFiles()
	}
	if change, known := compared.CoverageChange(); known {
		delta.CoverageChange = &change
	} else {
		delta.WhyNoCoverageChange = compared.WhyCoverageChangeIsUnknown()
	}
	if violations, evaluated := compared.Violations(); evaluated {
		delta.NewViolationsCount = violations.NewCount()
		delta.FixedViolationsCount = violations.ResolvedCount()
		delta.ExistingViolationsCount = violations.ExistingCount()
		delta.NewViolationIDs = violations.NewIdentifiers()
		delta.HasArchPrevious = compared.HasPreviousViolations()
	}
	return delta
}

func toEvidenceFileCoverage(files []standing.FileCoverage) []evidencedto.FileCoverage {
	if len(files) == 0 {
		return nil
	}
	out := make([]evidencedto.FileCoverage, 0, len(files))
	for _, file := range files {
		out = append(out, evidencedto.FileCoverage{
			FilePath:  file.Path(),
			Covered:   file.Covered(),
			Uncovered: file.Uncovered(),
		})
	}
	return out
}

func deltaFromChanges(found changes.Changes, compared bool, whyFixedUnknown string) Delta {
	if !compared {
		return Delta{}
	}
	fingerprints := make(map[string]bool, found.NewCount())
	for _, fingerprint := range found.NewFingerprints() {
		fingerprints[fingerprint] = true
	}
	return Delta{
		NewCount:        found.NewCount(),
		FixedCount:      found.ResolvedCount(),
		WhyFixedUnknown: whyFixedUnknown,
		ExistingCount:   found.ExistingCount(),
		NewFingerprints: fingerprints,
	}
}
