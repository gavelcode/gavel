package createcasefile

type Option func(*Command)

func WithAbsolute() Option {
	return func(c *Command) { c.absolute = true }
}
