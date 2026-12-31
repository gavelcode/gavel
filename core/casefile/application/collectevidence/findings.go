package collectevidence

import (
	"context"
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
)

type collectedFindings struct {
	evidences    []evidencedto.Evidence
	rawFiles     []RawFile
	buildWarning string
	unreported   []string
	reported     []string
	labels       reportedOn
}

func (h *Handler) collectFindings(ctx context.Context, cmd Command, targets []string) (collectedFindings, error) {
	if h.findings == nil {
		return collectedFindings{}, nil
	}
	run, err := h.findings.CollectFindings(ctx, cmd.Workspace(), targets, cmd.ToolSelection(), cmd.BazelConfigs())
	if err != nil {
		return collectedFindings{}, fmt.Errorf("findings: %w", err)
	}
	collected := collectedFindings{buildWarning: run.BuildWarning, unreported: run.Unreported}
	for _, report := range run.Reports {
		query, err := parsefind.NewQuery(report.Data, "sarif", report.Source, "code_quality")
		if err != nil {
			return collectedFindings{}, fmt.Errorf("findings: parse report of %s: %w", report.Source, err)
		}
		parsed, err := h.parseFindings.Execute(ctx, query)
		if err != nil {
			return collectedFindings{}, fmt.Errorf("findings: parse report of %s: %w", report.Source, err)
		}
		collected.evidences = append(collected.evidences, parsed.Evidence)
		if !slices.Contains(collected.reported, report.Source) {
			collected.reported = append(collected.reported, report.Source)
		}
		collected.labels = collected.labels.add(report.Source, report.Labels...)
		collected.rawFiles = append(collected.rawFiles, RawFile{Format: "sarif", Source: report.Source + ".sarif", Data: report.Data})
	}
	return collected, nil
}
