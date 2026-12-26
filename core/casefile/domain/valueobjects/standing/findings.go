package standing

import (
	"fmt"
	"sort"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type filing struct {
	subtype evidence.Subtype
	origin  Origin
}

type Findings struct {
	filed map[string]filing
	known map[evidence.Subtype]sources
}

func KnownFindings(bySubtype map[evidence.Subtype][]string) (Findings, error) {
	if len(bySubtype) == 0 {
		return Findings{}, nil
	}
	subtypes := make([]evidence.Subtype, 0, len(bySubtype))
	for subtype := range bySubtype {
		if !subtype.IsFindingBased() {
			return Findings{}, fmt.Errorf("%w: %s evidence does not carry findings", ErrInvalidStanding, subtype)
		}
		subtypes = append(subtypes, subtype)
	}
	sortSubtypes(subtypes)
	filed := make(map[string]filing)
	known := make(map[evidence.Subtype]sources, len(subtypes))
	for _, subtype := range subtypes {
		known[subtype] = sources{}
		for _, fingerprint := range sortedUnique(bySubtype[subtype]) {
			if _, taken := filed[fingerprint]; !taken {
				filed[fingerprint] = filing{subtype: subtype}
			}
		}
	}
	return Findings{filed: filed, known: known}, nil
}

func UnknownFindings() Findings { return Findings{} }

func (findings Findings) IsKnown() bool { return len(findings.known) > 0 }

func (findings Findings) Knows(subtype evidence.Subtype) bool {
	_, known := findings.known[subtype]
	return known
}

func (findings Findings) WithOrigins(origins map[string]Origin) Findings {
	filed := make(map[string]filing, len(findings.filed))
	for fingerprint, each := range findings.filed {
		if origin, stated := origins[fingerprint]; stated {
			each.origin = origin
		}
		filed[fingerprint] = each
	}
	return Findings{filed: filed, known: findings.known}
}

func (findings Findings) SubmittedBy(submitting map[evidence.Subtype][]evidence.Source) Findings {
	known := make(map[evidence.Subtype]sources, len(findings.known))
	for subtype, named := range findings.known {
		if listed, stated := submitting[subtype]; stated {
			named = sourcesOf(listed)
		}
		known[subtype] = named
	}
	return Findings{filed: findings.filed, known: known}
}

func (findings Findings) Origins() map[string]Origin {
	origins := make(map[string]Origin, len(findings.filed))
	for fingerprint, each := range findings.filed {
		origins[fingerprint] = each.origin
	}
	return copyOrigins(origins)
}

func (findings Findings) Fingerprints() []string {
	if len(findings.filed) == 0 {
		return nil
	}
	fingerprints := make([]string, 0, len(findings.filed))
	for fingerprint := range findings.filed {
		fingerprints = append(fingerprints, fingerprint)
	}
	sort.Strings(fingerprints)
	return fingerprints
}

func (findings Findings) BySubtype() map[evidence.Subtype][]string {
	if !findings.IsKnown() {
		return nil
	}
	grouped := make(map[evidence.Subtype][]string, len(findings.known))
	for subtype := range findings.known {
		grouped[subtype] = nil
	}
	for _, fingerprint := range findings.Fingerprints() {
		subtype := findings.filed[fingerprint].subtype
		grouped[subtype] = append(grouped[subtype], fingerprint)
	}
	return grouped
}

func (findings Findings) submits(subtype evidence.Subtype, source string) bool {
	named, submitted := findings.known[subtype]
	return submitted && named.answersFor(source)
}

func (findings Findings) keepingUnknownOf(previous Findings, observer Standing) Findings {
	if !findings.IsKnown() {
		return previous
	}
	filed := copyFiled(findings.filed)
	for fingerprint, each := range previous.filed {
		if _, seen := findings.filed[fingerprint]; seen {
			continue
		}
		if observer.answersForFinding(fingerprint, each) {
			continue
		}
		filed[fingerprint] = each
	}
	return assembled(filed, findings.known, previous.known)
}

func (findings Findings) joinedTo(previous Findings) Findings {
	if !findings.IsKnown() {
		return previous
	}
	if !previous.IsKnown() {
		return findings
	}
	filed := copyFiled(previous.filed)
	for fingerprint, each := range findings.filed {
		each.origin = filed[fingerprint].origin.seenAgainAs(each.origin)
		filed[fingerprint] = each
	}
	return assembled(filed, findings.known, previous.known)
}

func (findings Findings) retainingOnly(observer Standing) Findings {
	if !findings.IsKnown() {
		return findings
	}
	current := observer.findings
	filed := make(map[string]filing, len(findings.filed))
	moved := make(map[evidence.Subtype]sources)
	for fingerprint, each := range findings.filed {
		if seenAs, seen := current.filed[fingerprint]; seen {
			seenAs.origin = each.origin.seenAgainAs(seenAs.origin)
			filed[fingerprint] = seenAs
			moved[seenAs.subtype] = sources{}
			continue
		}
		if observer.answersForFinding(fingerprint, each) {
			continue
		}
		filed[fingerprint] = each
	}
	return assembled(filed, findings.known, moved)
}

func (findings Findings) spokenAboutBy(observer Standing) Findings {
	if !findings.IsKnown() {
		return findings
	}
	filed := make(map[string]filing, len(findings.filed))
	for fingerprint, each := range findings.filed {
		if observer.answersForFinding(fingerprint, each) {
			filed[fingerprint] = each
		}
	}
	return assembled(filed, findings.known)
}

func assembled(filed map[string]filing, knownSets ...map[evidence.Subtype]sources) Findings {
	known := make(map[evidence.Subtype]sources)
	for _, set := range knownSets {
		for subtype, named := range set {
			known[subtype] = known[subtype].joinedTo(named)
		}
	}
	if len(known) == 0 {
		return Findings{}
	}
	return Findings{filed: filed, known: known}
}

func copyFiled(source map[string]filing) map[string]filing {
	copied := make(map[string]filing, len(source))
	for fingerprint, each := range source {
		copied[fingerprint] = each
	}
	return copied
}

func sortSubtypes(subtypes []evidence.Subtype) {
	sort.Slice(subtypes, func(first, second int) bool { return subtypes[first].String() < subtypes[second].String() })
}
