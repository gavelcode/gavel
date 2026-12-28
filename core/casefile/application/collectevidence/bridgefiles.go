package collectevidence

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

const maxListedOffenders = 3

func (h *Handler) judgeBridge(ctx context.Context, bridge BridgeSpec, files []BridgeFile) BridgeResult {
	if reason := h.contractViolations(files); reason != "" {
		return BridgeResult{Evidences: []evidencedto.Evidence{bridgeFailure(bridge.Name, reason, false)}}
	}
	var findings []evidencedto.Evidence
	var raws []RawFile
	var failures []evidencedto.ToolFailure
	for _, file := range files {
		ingested, err := h.ingestBridgeFile(ctx, bridge, file)
		if err != nil {
			return BridgeResult{Evidences: []evidencedto.Evidence{bridgeFailure(bridge.Name, err.Error(), false)}}
		}
		findings = append(findings, ingested.evidence)
		raws = append(raws, ingested.raw)
		failures = append(failures, ingested.failures...)
	}
	result := BridgeResult{Evidences: findings, RawFiles: raws}
	for _, failed := range failures {
		result.Evidences = append(result.Evidences, bridgeFailure(bridge.Name, failed.Reason, failed.Degraded))
	}
	return result
}

type ingestedBridgeFile struct {
	evidence evidencedto.Evidence
	raw      RawFile
	failures []evidencedto.ToolFailure
}

func (h *Handler) ingestBridgeFile(ctx context.Context, bridge BridgeSpec, file BridgeFile) (ingestedBridgeFile, error) {
	tagged, err := h.submissions.MarkAsBridge(file.Data, bridge.Name)
	if err != nil {
		return ingestedBridgeFile{}, fmt.Errorf("%s: %w", file.Name, err)
	}
	failures, err := h.submissions.ToolFailures(file.Data)
	if err != nil {
		return ingestedBridgeFile{}, fmt.Errorf("%s: %w", file.Name, err)
	}
	query, err := parsefind.NewQuery(tagged, "sarif", bridge.Name, "code_quality")
	if err != nil {
		return ingestedBridgeFile{}, fmt.Errorf("%s: %w", file.Name, err)
	}
	parsed, err := h.parseFindings.Execute(ctx, query.WithProvenance(evidence.ProvenanceBridge))
	if err != nil {
		return ingestedBridgeFile{}, fmt.Errorf("%s: could not be ingested: %w", file.Name, err)
	}
	return ingestedBridgeFile{
		evidence: parsed.Evidence,
		raw:      RawFile{Format: "sarif", Source: bridge.Name, Data: tagged, Provenance: evidence.ProvenanceBridge.String()},
		failures: failures,
	}, nil
}

func (h *Handler) contractViolations(files []BridgeFile) string {
	var offenders []string
	for _, file := range files {
		if problems := h.submissions.ContractProblems(file.Data); len(problems) > 0 {
			offenders = append(offenders, fmt.Sprintf("%s: %s", file.Name, problems[0]))
		}
	}
	if len(offenders) == 0 {
		return ""
	}
	listed := offenders
	if len(listed) > maxListedOffenders {
		listed = listed[:maxListedOffenders]
	}
	reason := fmt.Sprintf("SARIF contract violated in %d of %d files (see gavel-tools docs/bridge.md): %s", len(offenders), len(files), strings.Join(listed, "; "))
	if extra := len(offenders) - len(listed); extra > 0 {
		reason += fmt.Sprintf("; and %d more", extra)
	}
	return reason
}
