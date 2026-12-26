package createcasefile

type Option func(*Command)

func WithScope(pattern string, excludes []string) Option {
	return func(c *Command) { c.scopePattern, c.scopeExcludes, c.hasScope = pattern, excludes, true }
}

func WithAbsolute() Option {
	return func(c *Command) { c.absolute = true }
}
