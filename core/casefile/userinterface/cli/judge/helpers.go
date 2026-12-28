package judge

import (
	"fmt"
	"io"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

func printBaselineStatus(writer io.Writer, baselines []judgeworkspace.PreparedBaseline) error {
	for _, baseline := range baselines {
		if baseline.HasPrevious {
			if _, err := fmt.Fprintf(writer, "  %s %s: baseline (%s): %d fingerprints, %d arch violations\n",
				ui.Dim.Render("·"), baseline.Project, baseline.Source, baseline.Fingerprints, baseline.ArchViolations); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(writer, "  %s %s: no previous baseline — evaluating all findings\n", ui.Dim.Render("·"), baseline.Project); err != nil {
				return err
			}
		}
	}
	return nil
}
