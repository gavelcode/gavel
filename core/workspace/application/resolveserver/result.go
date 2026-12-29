package resolveserver

type Result struct {
	Address string
	Token   string
}

func (r Result) Configured() bool { return r.Address != "" }
