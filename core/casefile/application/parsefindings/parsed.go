package parsefindings

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"

type Parsed struct {
	Driver          string
	RuleID          string
	Severity        finding.Severity
	FilePath        string
	Line            int
	Column          int
	Message         string
	LineText        string
	ToolFingerprint string
}
