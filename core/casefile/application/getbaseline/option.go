package getbaseline

import "strings"

type Option func(*Query)

func WithGavelspace(name string) Option {
	return func(q *Query) { q.gavelspace, q.hasGavelspace = strings.TrimSpace(name), true }
}
