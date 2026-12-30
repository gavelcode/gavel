package tokentext

import "regexp"

const (
	Prefix = "gav_"
	Hidden = "[redacted]"
)

var shape = regexp.MustCompile(regexp.QuoteMeta(Prefix) + `[A-Za-z0-9_-]{20,}`)

type Text string

func (t Text) Has() bool {
	return shape.MatchString(string(t))
}

func (t Text) Hide() string {
	return shape.ReplaceAllString(string(t), Hidden)
}
