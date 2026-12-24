package listserverruns

type Result struct {
	Branch      string
	AllBranches bool
	Runs        []RunView
}
