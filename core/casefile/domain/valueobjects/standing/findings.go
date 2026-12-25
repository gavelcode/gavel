package standing

import (
	"fmt"
	"sort"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Findings struct {
	filed map[string]evidence.Subtype
	known map[evidence.Subtype]struct{}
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
	filed := make(map[string]evidence.Subtype)
	known := make(map[evidence.Subtype]struct{}, len(subtypes))
	for _, subtype := range subtypes {
		known[subtype] = struct{}{}
		for _, fingerprint := range sortedUnique(bySubtype[subtype]) {
			if _, taken := filed[fingerprint]; !taken {
				filed[fingerprint] = subtype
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
		subtype := findings.filed[fingerprint]
		grouped[subtype] = append(grouped[subtype], fingerprint)
	}
	return grouped
}

func (findings Findings) keepingUnknownOf(previous Findings) Findings {
	if !findings.IsKnown() {
		return previous
	}
	filed := copyFiled(findings.filed)
	for fingerprint, subtype := range previous.filed {
		if _, seen := findings.filed[fingerprint]; seen {
			continue
		}
		if findings.Knows(subtype) {
			continue
		}
		filed[fingerprint] = subtype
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
	for fingerprint, subtype := range findings.filed {
		filed[fingerprint] = subtype
	}
	return assembled(filed, findings.known, previous.known)
}

func (findings Findings) retainingOnly(current Findings) Findings {
	if !findings.IsKnown() {
		return findings
	}
	filed := make(map[string]evidence.Subtype, len(findings.filed))
	moved := make(map[evidence.Subtype]struct{})
	for fingerprint, subtype := range findings.filed {
		if seenAs, seen := current.filed[fingerprint]; seen {
			filed[fingerprint] = seenAs
			moved[seenAs] = struct{}{}
			continue
		}
		if current.Knows(subtype) {
			continue
		}
		filed[fingerprint] = subtype
	}
	return assembled(filed, findings.known, moved)
}

func (findings Findings) spokenAboutBy(current Findings) Findings {
	if !findings.IsKnown() {
		return findings
	}
	filed := make(map[string]evidence.Subtype, len(findings.filed))
	for fingerprint, subtype := range findings.filed {
		if _, seen := current.filed[fingerprint]; seen || current.Knows(subtype) {
			filed[fingerprint] = subtype
		}
	}
	return assembled(filed, findings.known)
}

func assembled(filed map[string]evidence.Subtype, knownSets ...map[evidence.Subtype]struct{}) Findings {
	known := make(map[evidence.Subtype]struct{})
	for _, set := range knownSets {
		for subtype := range set {
			known[subtype] = struct{}{}
		}
	}
	if len(known) == 0 {
		return Findings{}
	}
	return Findings{filed: filed, known: known}
}

func copyFiled(source map[string]evidence.Subtype) map[string]evidence.Subtype {
	copied := make(map[string]evidence.Subtype, len(source))
	for fingerprint, subtype := range source {
		copied[fingerprint] = subtype
	}
	return copied
}

func sortSubtypes(subtypes []evidence.Subtype) {
	sort.Slice(subtypes, func(first, second int) bool { return subtypes[first].String() < subtypes[second].String() })
}
