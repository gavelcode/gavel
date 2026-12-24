package valueobjects

type Branch struct {
	value string
}

func NewBranch(value string) (Branch, error) {
	if err := requirePlainText("branch", value); err != nil {
		return Branch{}, err
	}
	return Branch{value: value}, nil
}

func (branch Branch) String() string { return branch.value }

func (branch Branch) IsZero() bool { return branch.value == "" }

func (branch Branch) Equal(other Branch) bool { return branch.value == other.value }
