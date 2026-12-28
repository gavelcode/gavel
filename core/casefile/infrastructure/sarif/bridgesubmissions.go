package sarif

import (
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type BridgeSubmissions struct{}

func NewBridgeSubmissions() *BridgeSubmissions {
	return &BridgeSubmissions{}
}

func (*BridgeSubmissions) ContractProblems(data []byte) []string {
	return ValidateBridgeSubmission(data)
}

func (*BridgeSubmissions) MarkAsBridge(data []byte, bridge string) ([]byte, error) {
	return TagRuns(data, map[string]any{
		"provenance": evidence.ProvenanceBridge.String(),
		"bridge":     bridge,
		"guaranteed": false,
	})
}

func (*BridgeSubmissions) ToolFailures(data []byte) ([]evidencedto.ToolFailure, error) {
	return NewParser().ParseToolExecutions(data)
}
