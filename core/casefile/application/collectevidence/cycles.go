package collectevidence

import (
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
)

const CyclesSource = "detect_cycles"

const cyclesNotCheckedReason = "circles between layers were not checked: the report does not say which layers depend on which, and detect_cycles needs gavel_tools 0.9.0 or newer"

type cyclesOutcome struct {
	evidence   []evidencedto.Evidence
	violations []evidencedto.Violation
	unchecked  []evidencedto.ToolFailure
}

func decideCycles(cmd Command, run ArchitectureRun) (cyclesOutcome, error) {
	if !cmd.DetectsCycles() || len(cmd.ScopedTargets()) > 0 {
		return cyclesOutcome{}, nil
	}
	if run.BuildWarning != "" || len(run.Unreported) > 0 {
		return cyclesOutcome{}, nil
	}
	if len(run.WithoutLayerDependencies) > 0 {
		failures := make([]evidencedto.ToolFailure, 0, len(run.WithoutLayerDependencies))
		for _, source := range run.WithoutLayerDependencies {
			failures = append(failures, evidencedto.ToolFailure{
				Tool:       source,
				Reason:     cyclesNotCheckedReason,
				Degraded:   true,
				Provenance: evidence.ProvenanceCatalog.String(),
			})
		}
		return cyclesOutcome{unchecked: failures}, nil
	}
	dependencies := make([]architecture.LayerDependency, 0, len(run.LayerDependencies))
	for index, reported := range run.LayerDependencies {
		dependency, err := architecture.NewLayerDependency(reported.SourceLayer, reported.TargetLayer, reported.SourcePkg, reported.TargetPkg, reported.File, reported.Line)
		if err != nil {
			return cyclesOutcome{}, fmt.Errorf("layer dependency %d of the architecture reports: %w", index, err)
		}
		dependencies = append(dependencies, dependency)
	}
	circles, err := architecture.CyclesOf(dependencies)
	if err != nil {
		return cyclesOutcome{}, fmt.Errorf("look for circles between layers: %w", err)
	}
	violations := make([]evidencedto.Violation, 0, len(circles))
	for _, circle := range circles {
		violations = append(violations, evidencedto.Violation{
			Rule:      circle.Rule(),
			SourcePkg: circle.SourcePkg(),
			TargetPkg: circle.TargetPkg(),
			Message:   circle.Message(),
		})
	}
	return cyclesOutcome{
		evidence: []evidencedto.Evidence{{
			Subtype:      evidence.SubtypeArchitecture.String(),
			Source:       CyclesSource,
			CollectedAt:  time.Now().UTC(),
			Architecture: &evidencedto.Architecture{Violations: violations},
		}},
		violations: violations,
	}, nil
}
