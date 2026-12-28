package changes

import (
	"fmt"
	"sort"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidChanges = failure.New("invalid changes", failure.Validation)
	ErrInvalidStatus  = failure.New("invalid finding status", failure.Validation)
)

type Changes struct {
	newFingerprints []string
	existing        int
	resolved        int
}

func New(newFingerprints []string, existing, resolved int) (Changes, error) {
	if existing < 0 {
		return Changes{}, fmt.Errorf("%w: existing findings cannot be negative, got %d", ErrInvalidChanges, existing)
	}
	if resolved < 0 {
		return Changes{}, fmt.Errorf("%w: resolved findings cannot be negative, got %d", ErrInvalidChanges, resolved)
	}
	distinct := make(map[string]struct{}, len(newFingerprints))
	for _, fingerprint := range newFingerprints {
		if strings.TrimSpace(fingerprint) == "" {
			return Changes{}, fmt.Errorf("%w: a new fingerprint cannot be empty", ErrInvalidChanges)
		}
		distinct[fingerprint] = struct{}{}
	}
	ordered := make([]string, 0, len(distinct))
	for fingerprint := range distinct {
		ordered = append(ordered, fingerprint)
	}
	sort.Strings(ordered)
	return Changes{newFingerprints: ordered, existing: existing, resolved: resolved}, nil
}

func Found(compared comparison.Comparison) (Changes, error) {
	classified := compared.Fingerprints()
	added := classified.NewIdentifiers()
	fingerprints := make([]string, 0, len(added))
	for fingerprint := range added {
		fingerprints = append(fingerprints, fingerprint)
	}
	found, err := New(fingerprints, classified.ExistingCount(), classified.ResolvedCount())
	if err != nil {
		return Changes{}, fmt.Errorf("changes of a comparison: %w", err)
	}
	return found, nil
}

func (changes Changes) NewFingerprints() []string {
	copied := make([]string, len(changes.newFingerprints))
	copy(copied, changes.newFingerprints)
	return copied
}

func (changes Changes) IsNew(fingerprint string) bool {
	index := sort.SearchStrings(changes.newFingerprints, fingerprint)
	return index < len(changes.newFingerprints) && changes.newFingerprints[index] == fingerprint
}

func (changes Changes) StatusOf(fingerprint string) Status {
	if changes.IsNew(fingerprint) {
		return StatusNew
	}
	return StatusExisting
}

func (changes Changes) NewCount() int      { return len(changes.newFingerprints) }
func (changes Changes) ExistingCount() int { return changes.existing }
func (changes Changes) ResolvedCount() int { return changes.resolved }
