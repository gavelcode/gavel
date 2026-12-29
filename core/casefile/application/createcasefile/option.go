package createcasefile

import "strings"

type Option func(*Command)

func WithScope(pattern string, excludes []string) Option {
	return func(c *Command) { c.scopePattern, c.scopeExcludes, c.hasScope = pattern, excludes, true }
}

func WithAbsolute() Option {
	return func(c *Command) { c.absolute = true }
}

func WithGavelspace(name string) Option {
	return func(c *Command) { c.gavelspace, c.hasGavelspace = strings.TrimSpace(name), true }
}
