package collectevidence

import (
	"context"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func (h *Handler) collectBridges(ctx context.Context, cmd Command, targets []string) (BridgeResult, error) {
	var result BridgeResult
	var packages reportedOn
	if h.bridges == nil {
		return result, nil
	}
	for _, bridge := range cmd.Bridges() {
		run, err := h.bridges.CollectBridge(ctx, cmd.Workspace(), targets, bridge, cmd.BazelConfigs())
		if err != nil {
			if interrupted := interruptedBy(ctx, "the bridge "+bridge.Name+" was running", err); interrupted != nil {
				return BridgeResult{}, interrupted
			}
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
		if len(judged.RawFiles) > 0 {
			for _, file := range run.Files {
				packages = packages.add(bridge.Name, file.Package)
			}
		}
	}
	result.Packages = packages.lists()
	return result, nil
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
