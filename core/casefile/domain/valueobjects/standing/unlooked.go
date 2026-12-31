package standing

import "sort"

func (standing Standing) NotLookingAt(places []Origin) Standing {
	standing.unlooked = nil
	for _, place := range places {
		if place.IsUnknown() {
			continue
		}
		if standing.unlooked == nil {
			standing.unlooked = make(map[Origin]struct{}, len(places))
		}
		standing.unlooked[place] = struct{}{}
	}
	return standing
}

func (standing Standing) leftOut(origin Origin) bool {
	_, left := standing.unlooked[origin]
	return left
}

func (standing Standing) WhatItWouldResolveOf(reference Standing) (findings []Origin, violations []Origin) {
	if standing.incomplete {
		return nil, nil
	}
	askedFindings := make(map[Origin]struct{})
	for fingerprint, filed := range reference.findings.filed {
		if !filed.origin.isKnown() {
			continue
		}
		if _, seen := standing.findings.filed[fingerprint]; seen {
			continue
		}
		if standing.answersForFinding(fingerprint, filed) {
			askedFindings[filed.origin] = struct{}{}
		}
	}
	askedViolations := make(map[Origin]struct{})
	for _, violationID := range reference.violations.ids {
		origin := reference.violations.originOf(violationID)
		if !origin.isKnown() || standing.violations.holds(violationID) {
			continue
		}
		if standing.answersForViolation(violationID, origin, reference.coverage.scope) {
			askedViolations[origin] = struct{}{}
		}
	}
	return sortedOrigins(askedFindings), sortedOrigins(askedViolations)
}

func sortedOrigins(asked map[Origin]struct{}) []Origin {
	listed := make([]Origin, 0, len(asked))
	for origin := range asked {
		listed = append(listed, origin)
	}
	sort.Slice(listed, func(i, j int) bool {
		if listed[i].source != listed[j].source {
			return listed[i].source < listed[j].source
		}
		return listed[i].place < listed[j].place
	})
	return listed
}
