package judge

import (
	"context"
	"fmt"
	"io"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

func bridgeSpecs(project declaredworkspace.Project) []collectevidence.BridgeSpec {
	specs := make([]collectevidence.BridgeSpec, 0, len(project.Bridges))
	for _, bridge := range project.Bridges {
		specs = append(specs, collectevidence.BridgeSpec{
			Name:        bridge.Name,
			Aspect:      bridge.Aspect,
			SARIFSuffix: bridge.SARIFSuffix,
			BuildFlags:  bridge.BuildFlags,
		})
	}
	return specs
}

func resolveGitInfo(ctx context.Context, source judgeworkspace.SourceContext, commitOverride, branchOverride string) (string, string, error) {
	commitSHA := commitOverride
	if commitSHA == "" {
		sha, err := source.CommitSHA(ctx)
		if err != nil {
			return "", "", err
		}
		commitSHA = sha
	}

	branch := branchOverride
	if branch == "" {
		b, err := source.Branch(ctx)
		if err != nil {
			return "", "", err
		}
		branch = b
	}
	return commitSHA, branch, nil
}

func validateStructure(writer io.Writer, verifier judgeworkspace.StructureVerifier, workspace string) error {
	issues, err := verifier.VerifyStructure(workspace)
	if err != nil {
		return err
	}

	if len(issues) > 0 {
		for _, issue := range issues {
			if _, err := fmt.Fprintf(writer, "  %s %s\n", ui.Dim.Render("·"), issue); err != nil {
				return err
			}
		}
		return fmt.Errorf("gavel structure invalid — run `gavel init` first")
	}
	return nil
}

func printBaselineStatus(writer io.Writer, result preparebaseline.Result) error {
	for _, baseline := range result.Baselines {
		if baseline.HasPrevious {
			if _, err := fmt.Fprintf(writer, "  %s %s: baseline (%s): %d fingerprints, %d arch violations\n",
				ui.Dim.Render("·"), baseline.ProjectName, baseline.Source, baseline.FingerprintCount, len(baseline.ArchIDs)); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(writer, "  %s %s: no previous baseline — evaluating all findings\n", ui.Dim.Render("·"), baseline.ProjectName); err != nil {
				return err
			}
		}
	}
	return nil
}

func hasUnapprovedVerdict(results []judgeworkspace.Result) bool {
	for _, r := range results {
		if !finalize.Approves(r.Verdict) {
			return true
		}
	}
	return false
}
