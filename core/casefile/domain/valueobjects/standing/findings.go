package standing

type Findings struct {
	fingerprints []string
	known        bool
}

func KnownFindings(fingerprints []string) Findings {
	return Findings{fingerprints: sortedUnique(fingerprints), known: true}
}

func UnknownFindings() Findings { return Findings{} }

func (findings Findings) IsKnown() bool { return findings.known }

func (findings Findings) Fingerprints() []string { return copyStrings(findings.fingerprints) }

func (findings Findings) retainingOnly(current Findings) Findings {
	if !findings.known || !current.known {
		return findings
	}
	return Findings{fingerprints: intersection(findings.fingerprints, current.fingerprints), known: true}
}

func (findings Findings) joinedTo(previous Findings) Findings {
	if !findings.known {
		return previous
	}
	if !previous.known {
		return findings
	}
	return Findings{fingerprints: sortedUnique(append(copyStrings(findings.fingerprints), previous.fingerprints...)), known: true}
}
