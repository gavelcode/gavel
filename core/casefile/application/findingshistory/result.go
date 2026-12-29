package findingshistory

import "time"

type Day struct {
	Date          time.Time
	TotalFindings *int
}

type Result struct {
	Items []Day
}
