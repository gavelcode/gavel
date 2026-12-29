package console

import (
	"fmt"
	"io"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

func printBaselineStatus(writer io.Writer, baselines []judgeworkspace.PreparedBaseline) error {
	for _, baseline := range baselines {
		if baseline.HasPrevious {
			if _, err := fmt.Fprintf(writer, "  %s %s: baseline (%s): %s, %s\n",
				ui.Dim.Render("·"), baseline.Project, baseline.Source, knownCount(baseline.FingerprintsKnown, baseline.Fingerprints, "%d fingerprints", "findings unknown"),
				knownCount(baseline.ArchViolationsKnown, baseline.ArchViolations, "%d arch violations", "architecture unknown")); err != nil {
				return fmt.Errorf("write the baseline status: %w", err)
			}
		} else {
			if _, err := fmt.Fprintf(writer, "  %s %s: no previous baseline — evaluating all findings\n", ui.Dim.Render("·"), baseline.Project); err != nil {
				return fmt.Errorf("write the baseline status: %w", err)
			}
		}
	}
	return nil
}

func knownCount(known bool, count int, format, unknown string) string {
	if !known {
		return unknown
	}
	return fmt.Sprintf(format, count)
}
