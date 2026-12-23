package sendtoserver

type Result struct {
	Judgement           Judgement
	ServerDefaultBranch string
	PleadingFailure     error
	GateAdopted         bool
}
