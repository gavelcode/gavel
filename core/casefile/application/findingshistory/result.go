package findingshistory

import "time"

type Day struct {
	Date           time.Time
	TotalFindings  *int
	FormerBranches []string
}

type Result struct {
	Items []Day
}
