package affectedtargets

type Result struct {
	Targets    []string
	Incomplete string
	Cause      error
}
