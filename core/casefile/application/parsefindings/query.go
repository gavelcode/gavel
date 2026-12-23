package parsefindings

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Query struct {
	data       []byte
	format     string
	source     string
	subtype    evidence.Subtype
	provenance evidence.Provenance
}

func NewQuery(data []byte, format, source, subtype string) (Query, error) {
	if len(data) == 0 {
		return Query{}, fmt.Errorf("%w: data must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(format) == "" {
		return Query{}, fmt.Errorf("%w: format must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(source) == "" {
		return Query{}, fmt.Errorf("%w: source must not be empty", ErrInvalidQuery)
	}
	parsedSubtype, err := evidence.NewSubtype(subtype)
	if err != nil {
		return Query{}, fmt.Errorf("%w: %s", ErrInvalidQuery, err.Error())
	}
	if !parsedSubtype.IsFindingBased() {
		return Query{}, fmt.Errorf("%w: subtype %q is not finding-based", ErrInvalidQuery, subtype)
	}
	copied := make([]byte, len(data))
	copy(copied, data)
	return Query{
		data:    copied,
		format:  format,
		source:  source,
		subtype: parsedSubtype,
	}, nil
}

func (c Query) WithProvenance(provenance evidence.Provenance) Query {
	c.provenance = provenance
	return c
}

func (c Query) WithProvenanceName(name string) (Query, error) {
	provenance, err := evidence.NewProvenance(name)
	if err != nil {
		return Query{}, fmt.Errorf("%w: %w", ErrInvalidQuery, err)
	}
	return c.WithProvenance(provenance), nil
}

func (c Query) Provenance() evidence.Provenance { return c.provenance }

func (c Query) Data() []byte {
	copied := make([]byte, len(c.data))
	copy(copied, c.data)
	return copied
}
func (c Query) Format() string            { return c.format }
func (c Query) Source() string            { return c.source }
func (c Query) Subtype() evidence.Subtype { return c.subtype }
