package standing

type Violations struct {
	ids   []string
	known bool
}

func KnownViolations(ids []string) Violations {
	return Violations{ids: sortedUnique(ids), known: true}
}

func UnknownViolations() Violations { return Violations{} }

func (violations Violations) IsKnown() bool { return violations.known }

func (violations Violations) IDs() []string { return copyStrings(violations.ids) }

func (violations Violations) retainingOnly(current Violations) Violations {
	if !violations.known || !current.known {
		return violations
	}
	return Violations{ids: intersection(violations.ids, current.ids), known: true}
}
