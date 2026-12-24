package valueobjects

type CommitSHA struct {
	value string
}

func NewCommitSHA(value string) (CommitSHA, error) {
	if err := requirePlainText("commitSHA", value); err != nil {
		return CommitSHA{}, err
	}
	return CommitSHA{value: value}, nil
}

func (sha CommitSHA) String() string { return sha.value }

func (sha CommitSHA) IsZero() bool { return sha.value == "" }

func (sha CommitSHA) Equal(other CommitSHA) bool { return sha.value == other.value }
