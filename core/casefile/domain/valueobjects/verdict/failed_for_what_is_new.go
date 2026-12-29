package verdict

type Run struct {
	absolute bool
}

func RunOf(absolute bool) Run { return Run{absolute: absolute} }

func (r Run) FailedForWhatIsNew(failed bool) bool { return !r.absolute && failed }
