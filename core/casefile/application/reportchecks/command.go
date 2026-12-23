package reportchecks

import (
	"fmt"
	"strings"
)

type Command struct {
	checkRun CheckRun
	prNumber int
}

func NewCommand(checkRun CheckRun, prNumber int) (Command, error) {
	if strings.TrimSpace(checkRun.Name) == "" {
		return Command{}, fmt.Errorf("%w: check run name must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(checkRun.HeadSHA) == "" {
		return Command{}, fmt.Errorf("%w: head SHA must not be empty", ErrInvalidCommand)
	}
	if checkRun.Conclusion != ConclusionSuccess && checkRun.Conclusion != ConclusionFailure {
		return Command{}, fmt.Errorf("%w: conclusion %q is not supported", ErrInvalidCommand, checkRun.Conclusion)
	}
	if prNumber < 0 {
		return Command{}, fmt.Errorf("%w: pull request number must not be negative", ErrInvalidCommand)
	}
	copied := checkRun
	copied.Annotations = append([]Annotation(nil), checkRun.Annotations...)
	return Command{checkRun: copied, prNumber: prNumber}, nil
}

func (c Command) CheckRun() CheckRun {
	copied := c.checkRun
	copied.Annotations = append([]Annotation(nil), c.checkRun.Annotations...)
	return copied
}

func (c Command) PRNumber() int { return c.prNumber }
