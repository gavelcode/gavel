package judgeworkspace

import "strings"

type MissingBranch int

const (
	BranchKnown MissingBranch = iota
	BranchMissingJudgedHere
	BranchMissingSent
	BranchMissingSentWithPullRequest
)

func (m MissingBranch) Missing() bool { return m != BranchKnown }

func (m MissingBranch) Sentence() string {
	const prefix = "the checkout has no branch, so "
	switch m {
	case BranchMissingJudgedHere:
		return prefix + "the result does not say which branch it is of"
	case BranchMissingSent:
		return prefix + "the run counts for neither the state nor the baseline of a branch"
	case BranchMissingSentWithPullRequest:
		return prefix + "the run counts for the pull request but not for the state nor the baseline of a branch"
	}
	return ""
}

func (m MissingBranch) Warning() string { return "warning: " + m.Sentence() + "; pass --branch" }

func (m MissingBranch) noteText() string {
	text := m.Sentence()
	return strings.ToUpper(text[:1]) + text[1:] + ": pass --branch."
}
