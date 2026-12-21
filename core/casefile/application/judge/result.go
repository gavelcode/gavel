package judge

import "github.com/usegavel/gavel/core/shared/application/event"

type Result struct {
	CaseFileID string
	Verdict    VerdictView
	Events     []event.Event
}
