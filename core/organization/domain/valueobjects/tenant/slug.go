package tenant

import (
	"fmt"
	"strings"
)

const tenantSlugMaxLen = 63

type Slug struct {
	value string
}

func (slug Slug) IsZero() bool { return slug.value == "" }

func NewSlug(raw string) (Slug, error) {
	normalised := strings.ToLower(strings.TrimSpace(raw))
	if normalised == "" {
		return Slug{}, fmt.Errorf("%w: slug must not be empty", ErrInvalidTenant)
	}
	if len(normalised) > tenantSlugMaxLen {
		return Slug{}, fmt.Errorf("%w: slug must be at most %d characters", ErrInvalidTenant, tenantSlugMaxLen)
	}
	if strings.HasPrefix(normalised, "-") || strings.HasSuffix(normalised, "-") {
		return Slug{}, fmt.Errorf("%w: slug must not start or end with a hyphen", ErrInvalidTenant)
	}
	for _, char := range normalised {
		if !isSlugRune(char) {
			return Slug{}, fmt.Errorf("%w: slug may only contain lowercase letters, digits, and hyphens", ErrInvalidTenant)
		}
	}
	return Slug{value: normalised}, nil
}

func (slug Slug) String() string { return slug.value }

func (slug Slug) Equal(other Slug) bool { return slug.value == other.value }

func isSlugRune(char rune) bool {
	switch {
	case char >= 'a' && char <= 'z':
		return true
	case char >= '0' && char <= '9':
		return true
	case char == '-':
		return true
	}
	return false
}
