package gateinput

import "fmt"

type RuleError struct {
	index   int
	subtype string
	cause   error
}

func (e *RuleError) Error() string {
	return fmt.Sprintf("rules[%d]: rule %q: %s", e.index, e.subtype, e.cause.Error())
}

func (e *RuleError) Unwrap() error { return e.cause }

func (e *RuleError) Index() int { return e.index }

func (e *RuleError) Subtype() string { return e.subtype }

func (e *RuleError) Cause() error { return e.cause }
