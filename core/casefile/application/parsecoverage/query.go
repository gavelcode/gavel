package parsecoverage

import (
	"fmt"
	"strings"
)

type Query struct {
	data   []byte
	format string
	source string
}

func NewQuery(data []byte, format, source string) (Query, error) {
	if len(data) == 0 {
		return Query{}, fmt.Errorf("%w: data must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(format) == "" {
		return Query{}, fmt.Errorf("%w: format must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(source) == "" {
		return Query{}, fmt.Errorf("%w: source must not be empty", ErrInvalidQuery)
	}
	copied := make([]byte, len(data))
	copy(copied, data)
	return Query{
		data:   copied,
		format: format,
		source: source,
	}, nil
}

func (c Query) Data() []byte {
	copied := make([]byte, len(c.data))
	copy(copied, c.data)
	return copied
}
func (c Query) Format() string { return c.format }
func (c Query) Source() string { return c.source }
