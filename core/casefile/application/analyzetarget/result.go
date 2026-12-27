package analyzetarget

import "time"

type Finding struct {
	Tool        string
	RuleID      string
	Severity    string
	FilePath    string
	Line        int
	Message     string
	Fingerprint string
}

type ToolFailure struct {
	Tool     string
	Reason   string
	Degraded bool
}

type Analysis struct {
	Findings     []Finding
	ToolFailures []ToolFailure
}

type Result struct {
	Target       string
	Findings     []Finding
	ToolFailures []ToolFailure
	Duration     time.Duration
}
