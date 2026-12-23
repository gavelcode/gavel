package failure

import "errors"

type Kind int

const (
	Internal Kind = iota

	Validation

	NotFound

	Conflict

	Forbidden
)

type Message string

type Failure interface {
	error
	Kind() Kind
}

type sentinel struct {
	msg  Message
	kind Kind
}

func (s *sentinel) Error() string { return string(s.msg) }

func (s *sentinel) Kind() Kind { return s.kind }

func New(msg Message, kind Kind) Failure {
	return &sentinel{msg: msg, kind: kind}
}

func Of(err error) Kind {
	if err == nil {
		return Internal
	}
	var k interface{ Kind() Kind }
	if errors.As(err, &k) {
		return k.Kind()
	}
	return Internal
}
