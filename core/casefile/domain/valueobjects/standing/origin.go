package standing

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"

type Origin struct {
	source string
	place  string
}

func NewOrigin(source evidence.Source, place string) Origin {
	return Origin{source: source.String(), place: place}
}

func (origin Origin) Source() (evidence.Source, bool) {
	if origin.source == "" {
		return evidence.Source{}, false
	}
	source, err := evidence.NewSource(origin.source)
	if err != nil {
		return evidence.Source{}, false
	}
	return source, true
}

func (origin Origin) Place() (string, bool) { return origin.place, origin.place != "" }

func (origin Origin) IsUnknown() bool { return origin.source == "" && origin.place == "" }

func (origin Origin) isKnown() bool { return origin.source != "" && origin.place != "" }

func (origin Origin) Equal(other Origin) bool { return origin == other }

func (origin Origin) WithoutPlace() Origin { return Origin{source: origin.source} }

func (origin Origin) seenAgainAs(current Origin) Origin {
	if current.IsUnknown() {
		return origin
	}
	return current
}

type sources map[string]struct{}

func sourcesOf(submitting []evidence.Source) sources {
	named := make(sources, len(submitting))
	for _, source := range submitting {
		named[source.String()] = struct{}{}
	}
	return named
}

func (named sources) answersFor(source string) bool {
	if len(named) == 0 || source == "" {
		return true
	}
	_, submitted := named[source]
	return submitted
}

func (named sources) joinedTo(other sources) sources {
	joined := make(sources, len(named)+len(other))
	for source := range named {
		joined[source] = struct{}{}
	}
	for source := range other {
		joined[source] = struct{}{}
	}
	return joined
}

func copyOrigins(source map[string]Origin) map[string]Origin {
	if len(source) == 0 {
		return nil
	}
	copied := make(map[string]Origin, len(source))
	for key, origin := range source {
		if !origin.IsUnknown() {
			copied[key] = origin
		}
	}
	if len(copied) == 0 {
		return nil
	}
	return copied
}
