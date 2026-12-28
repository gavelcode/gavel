package finding

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Content struct {
	subtype  evidence.Subtype
	findings []Finding
}

func NewContent(subtype evidence.Subtype, findings []Finding) (Content, error) {
	if !subtype.IsFindingBased() {
		return Content{}, fmt.Errorf("%w: subtype %q is not finding-based", ErrInvalidContent, subtype)
	}

	return Content{
		subtype:  subtype,
		findings: Distinct(findings),
	}, nil
}

func Distinct(findings []Finding) []Finding {
	kept := make([]Finding, 0, len(findings))
	position := make(map[string]int, len(findings))
	for _, candidate := range findings {
		fingerprint := candidate.ID().Value()
		if at, repeated := position[fingerprint]; repeated {
			if candidate.Severity().IsWorseThan(kept[at].Severity()) ||
				(!kept[at].Severity().IsWorseThan(candidate.Severity()) && candidate.precedes(kept[at])) {
				kept[at] = candidate
			}
			continue
		}
		position[fingerprint] = len(kept)
		kept = append(kept, candidate)
	}
	return kept
}

func (fc Content) Type() evidence.Type {
	return fc.subtype.Type()
}

func (fc Content) Subtype() evidence.Subtype {
	return fc.subtype
}

func (fc Content) Findings() []Finding {
	copied := make([]Finding, len(fc.findings))
	copy(copied, fc.findings)
	return copied
}

func (fc Content) Merge(other evidence.Content) (evidence.Content, error) {
	otherFindings, ok := other.(Content)
	if !ok {
		return nil, fmt.Errorf("%w: cannot merge finding content with %T", ErrInvalidContent, other)
	}
	if fc.subtype != otherFindings.subtype {
		return nil, fmt.Errorf("%w: cannot merge findings with subtypes %q and %q", ErrInvalidContent, fc.subtype, otherFindings.subtype)
	}
	merged := make([]Finding, 0, len(fc.findings)+len(otherFindings.findings))
	merged = append(merged, fc.findings...)
	merged = append(merged, otherFindings.findings...)
	return NewContent(fc.subtype, merged)
}

func (fc Content) Equal(other evidence.Content) bool {
	same, ok := other.(Content)
	if !ok {
		return false
	}
	return fc.subtype == same.subtype && slices.Equal(fc.findings, same.findings)
}
