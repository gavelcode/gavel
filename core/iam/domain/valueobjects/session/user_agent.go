package session

type UserAgent struct {
	value string
}

func NewUserAgent(value string) UserAgent { return UserAgent{value: value} }

func (agent UserAgent) String() string { return agent.value }

func (agent UserAgent) Equal(other UserAgent) bool { return agent.value == other.value }
