package collectevidence

import (
	"context"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func (h *Handler) collectBridges(ctx context.Context, cmd Command, targets []string) BridgeResult {
	var result BridgeResult
	if h.bridges == nil {
		return result
	}
	for _, bridge := range cmd.Bridges() {
		run, err := h.bridges.CollectBridge(ctx, cmd.Workspace(), targets, bridge, cmd.BazelConfigs())
		if err != nil {
			result.Evidences = append(result.Evidences, bridgeFailure(bridge.Name, err.Error(), false))
			continue
		}
		if run.NothingHere != "" {
			if len(cmd.ScopedTargets()) == 0 {
				result.Evidences = append(result.Evidences, bridgeFailure(bridge.Name, run.NothingHere, false))
			}
			continue
		}
		judged := h.judgeBridge(ctx, bridge, run.Files)
		result.Evidences = append(result.Evidences, judged.Evidences...)
		result.RawFiles = append(result.RawFiles, judged.RawFiles...)
	}
	return result
}

func bridgeFailure(name, reason string, degraded bool) evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     evidence.SubtypeToolExecution.String(),
		Source:      name,
		CollectedAt: time.Now().UTC(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{{
			Tool:       name,
			Reason:     reason,
			Degraded:   degraded,
			Provenance: evidence.ProvenanceBridge.String(),
		}}},
	}
}
