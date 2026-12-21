package valueobjects

import (
	"fmt"
	"strings"
)

type CommitSHA struct {
	value string
}

func NewCommitSHA(value string) (CommitSHA, error) {
	if strings.TrimSpace(value) == "" {
		return CommitSHA{}, fmt.Errorf("%w: commitSHA must not be empty", ErrInvalidCaseFile)
	}
	return CommitSHA{value: value}, nil
}

func (sha CommitSHA) String() string { return sha.value }

func (sha CommitSHA) IsZero() bool { return sha.value == "" }

func (sha CommitSHA) Equal(other CommitSHA) bool { return sha.value == other.value }
