package standing

type Violations struct {
	ids      []string
	known    bool
	formerly map[string]string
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

func (violations Violations) FormerlyKnownAs(former map[string]string) Violations {
	violations.formerly = copyNames(former)
	return violations
}

func (violations Violations) renamedAfter(current Violations) Violations {
	if !violations.known || len(current.formerly) == 0 {
		return violations
	}
	answering := make(map[string][]string, len(current.formerly))
	for id, former := range current.formerly {
		answering[former] = append(answering[former], id)
	}
	renamed := make([]string, 0, len(violations.ids))
	for _, id := range violations.ids {
		if replacements, formerName := answering[id]; formerName {
			renamed = append(renamed, replacements...)
			continue
		}
		renamed = append(renamed, id)
	}
	return Violations{ids: sortedUnique(renamed), known: true, formerly: violations.formerly}
}

func copyNames(source map[string]string) map[string]string {
	if len(source) == 0 {
		return nil
	}
	copied := make(map[string]string, len(source))
	for id, former := range source {
		copied[id] = former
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
	return Violations{
		ids:      sortedUnique(append(copyStrings(violations.ids), previous.ids...)),
		known:    true,
		formerly: violations.formerly,
	}
}
