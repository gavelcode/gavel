package standing

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Violations struct {
	ids       []string
	known     bool
	formerly  map[string]string
	origins   map[string]Origin
	submitted sources
}

func KnownViolations(ids []string) Violations {
	return Violations{ids: sortedUnique(ids), known: true}
}

func UnknownViolations() Violations { return Violations{} }

func (violations Violations) IsKnown() bool { return violations.known }

func (violations Violations) IDs() []string { return copyStrings(violations.ids) }

func (violations Violations) WithOrigins(origins map[string]Origin) Violations {
	violations.origins = copyOrigins(origins)
	return violations
}

func (violations Violations) Origins() map[string]Origin {
	listed := make(map[string]Origin, len(violations.ids))
	for _, violationID := range violations.ids {
		listed[violationID] = violations.origins[violationID]
	}
	return copyOrigins(listed)
}

func (violations Violations) SubmittedBy(submitting []evidence.Source) Violations {
	violations.submitted = sourcesOf(submitting)
	return violations
}

func (violations Violations) holds(violationID string) bool {
	for _, held := range violations.ids {
		if held == violationID {
			return true
		}
	}
	return false
}

func (violations Violations) originOf(violationID string) Origin {
	return violations.origins[violationID]
}

func (violations Violations) retainingOnly(observer Standing, heldOver projectvo.Scope) Violations {
	current := observer.violations
	if !violations.known || !current.known {
		return violations
	}
	var kept []string
	origins := make(map[string]Origin)
	for _, violationID := range violations.ids {
		if current.holds(violationID) {
			kept = append(kept, violationID)
			origins[violationID] = violations.originOf(violationID).seenAgainAs(current.originOf(violationID))
			continue
		}
		if observer.answersForViolation(violationID, violations.originOf(violationID), heldOver) {
			continue
		}
		kept = append(kept, violationID)
		origins[violationID] = violations.originOf(violationID)
	}
	return Violations{ids: kept, known: true, origins: copyOrigins(origins)}
}

func (violations Violations) keepingUnknownOf(previous Violations, observer Standing, heldOver projectvo.Scope) Violations {
	if !violations.known {
		return previous
	}
	kept := copyStrings(violations.ids)
	origins := make(map[string]Origin, len(violations.ids))
	for _, violationID := range violations.ids {
		origins[violationID] = violations.originOf(violationID)
	}
	for _, violationID := range previous.ids {
		if violations.holds(violationID) {
			origins[violationID] = previous.originOf(violationID).seenAgainAs(violations.originOf(violationID))
			continue
		}
		if observer.answersForViolation(violationID, previous.originOf(violationID), heldOver) {
			continue
		}
		kept = append(kept, violationID)
		origins[violationID] = previous.originOf(violationID)
	}
	return Violations{ids: sortedUnique(kept), known: true, formerly: violations.formerly, origins: copyOrigins(origins), submitted: violations.submitted}
}

func (violations Violations) FormerlyKnownAs(former map[string]string) Violations {
	violations.formerly = copyNames(former)
	return violations
}

func (violations Violations) renamedAfter(current Violations) Violations {
	if !violations.known || len(current.formerly) == 0 {
		return violations
	}
	answering := make(map[string][]string, len(current.formerly))
	for violationID, former := range current.formerly {
		answering[former] = append(answering[former], violationID)
	}
	renamed := make([]string, 0, len(violations.ids))
	origins := make(map[string]Origin, len(violations.ids))
	for _, violationID := range violations.ids {
		if replacements, formerName := answering[violationID]; formerName {
			renamed = append(renamed, replacements...)
			for _, replacement := range replacements {
				origins[replacement] = violations.originOf(violationID)
			}
			continue
		}
		renamed = append(renamed, violationID)
		origins[violationID] = violations.originOf(violationID)
	}
	return Violations{ids: sortedUnique(renamed), known: true, formerly: violations.formerly, origins: copyOrigins(origins), submitted: violations.submitted}
}

func copyNames(source map[string]string) map[string]string {
	if len(source) == 0 {
		return nil
	}
	copied := make(map[string]string, len(source))
	for violationID, former := range source {
		copied[violationID] = former
	}
	return copied
}

func (violations Violations) joinedTo(previous Violations) Violations {
	if !violations.known {
		return previous
	}
	if !previous.known {
		return violations
	}
	origins := make(map[string]Origin, len(violations.ids)+len(previous.ids))
	for _, violationID := range previous.ids {
		origins[violationID] = previous.originOf(violationID)
	}
	for _, violationID := range violations.ids {
		origins[violationID] = origins[violationID].seenAgainAs(violations.originOf(violationID))
	}
	return Violations{
		ids:       sortedUnique(append(copyStrings(violations.ids), previous.ids...)),
		known:     true,
		formerly:  violations.formerly,
		origins:   copyOrigins(origins),
		submitted: violations.submitted,
	}
}

func (violations Violations) spokenAboutBy(observer Standing, heldOver projectvo.Scope) Violations {
	current := observer.violations
	if !violations.known || !current.known {
		return violations
	}
	var answered []string
	origins := make(map[string]Origin)
	for _, violationID := range violations.ids {
		if current.holds(violationID) || observer.answersForViolation(violationID, violations.originOf(violationID), heldOver) {
			answered = append(answered, violationID)
			origins[violationID] = violations.originOf(violationID)
		}
	}
	return Violations{ids: answered, known: true, formerly: violations.formerly, origins: copyOrigins(origins)}
}
