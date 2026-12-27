package judge

import (
	"context"
	"fmt"
	"io"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/pipeline"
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

func resolveGitInfo(ctx context.Context, source SourceContext, commitOverride, branchOverride string) (string, string, error) {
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

func validateStructure(writer io.Writer, verifier StructureVerifier, workspace string) error {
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

func prepareBaselines(ctx context.Context, deps deps, tenantID string, projects []declaredworkspace.Project, delegated bool, serverURL string, extra ...preparebaseline.HandlerOption) (preparebaseline.Result, error) {
	inputs := make([]preparebaseline.ProjectInput, 0, len(projects))
	for _, p := range projects {
		inputs = append(inputs, preparebaseline.ProjectInput{ID: p.ID, Key: p.Key, Name: p.Name, DefaultBranch: p.DefaultBranch})
	}
	cmd, err := preparebaseline.NewCommand(tenantID, inputs)
	if err != nil {
		deps.log.WarnContext(ctx, "baseline preparation refused", "error", err)
		return preparebaseline.Result{}, nil
	}

	var opts []preparebaseline.HandlerOption
	opts = append(opts, preparebaseline.WithBaselineLogger(deps.log))
	if deps.server != nil {
		opts = append(opts, preparebaseline.WithFetcher(deps.server), preparebaseline.WithOnlyTheServerBaseline())
		if !delegated {
			opts = append(opts, preparebaseline.WithFailWhenTheServerBaselineIsUnreadable())
		}
	}

	opts = append(opts, extra...)

	handler := preparebaseline.NewHandler(deps.baselines, opts...)
	result, err := handler.Execute(ctx, cmd)
	if err != nil && deps.server != nil && !delegated {
		return preparebaseline.Result{}, fmt.Errorf("the baseline on the server %s could not be read: %w; without a server (--server, GAVEL_SERVER_URL or server.url in gavel.yaml) this run compares against .gavel/baseline", serverURL, err)
	}
	if err != nil {
		return preparebaseline.Result{}, fmt.Errorf("prepare the baselines: %w", err)
	}
	return result, nil
}

func prepareGates(ctx context.Context, deps deps, view declaredworkspace.Workspace, sent bool) (map[string]string, error) {
	if deps.server == nil || sent {
		return nil, nil
	}
	inputs := make([]preparegate.ProjectInput, 0, len(view.Projects))
	for _, project := range view.Projects {
		inputs = append(inputs, preparegate.ProjectInput{ID: project.ID, Key: project.Key, Name: project.Name})
	}
	cmd, err := preparegate.NewCommand(view.TenantID, inputs)
	if err != nil {
		return nil, fmt.Errorf("prepare the quality gates: %w", err)
	}
	result, err := preparegate.NewHandler(deps.server, deps.projectGates).Execute(ctx, cmd)
	if err != nil {
		return nil, fmt.Errorf("the quality gate on the server could not be read: %w; without a server (--server, GAVEL_SERVER_URL or server.url in gavel.yaml) this run uses the gate of gavel.yaml", err)
	}
	from := make(map[string]string, len(result.Gates))
	for _, gate := range result.Gates {
		from[gate.ProjectName] = gate.From
	}
	return from, nil
}

func markWhereTheGateCameFrom(results []pipeline.Result, draftGates map[string]string, serverURL string) {
	for index := range results {
		result := &results[index]
		switch {
		case result.JudgedBy == pipeline.JudgedByServer && result.GateAdopted:
			result.GateFrom = preparegate.FromGavelYaml
		case result.JudgedBy == pipeline.JudgedByServer:
			result.GateFrom = preparegate.FromServer
		case draftGates[result.Name] != "":
			result.GateFrom = draftGates[result.Name]
			result.ServerURL = serverURL
		default:
			result.GateFrom = preparegate.FromGavelYaml
		}
	}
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

func hasFailedVerdict(results []pipeline.Result) bool {
	for _, r := range results {
		if r.Verdict == "fail" {
			return true
		}
	}
	return false
}
