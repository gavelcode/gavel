package render

import (
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/tree"
)

func Findings(projResult judgeworkspace.ProjectResult) string {
	items := make([]FindingItem, 0, len(projResult.Findings))
	for _, finding := range projResult.Findings {
		items = append(items, FindingItem{
			FilePath: finding.FilePath,
			Line:     finding.Line,
			Severity: finding.Severity,
			Message:  finding.Message,
			Tool:     finding.Tool,
			RuleID:   finding.RuleID,
			IsNew:    projResult.Delta.NewFingerprints[finding.FingerprintID],
			IsBridge: evidencedto.IsBridge(finding.Provenance),
		})
	}
	vItems := make([]ViolationItem, 0, len(projResult.Violations))
	for _, verdict := range projResult.Violations {
		vItems = append(vItems, ViolationItem{
			Rule:      verdict.Rule,
			SourcePkg: verdict.SourcePkg,
			TargetPkg: verdict.TargetPkg,
			Message:   verdict.Message,
			IsNew:     projResult.Delta.NewViolationIDs[verdict.ID()],
		})
	}
	return FindingsBlock(items) + ToolSummary(items) + ViolationsBlock(vItems)
}

func CoverageSummary(projResult judgeworkspace.ProjectResult) string {
	if len(projResult.CoverageByFile) == 0 {
		return ""
	}
	files := make([]tree.FileCoverage, 0, len(projResult.CoverageByFile))
	for _, fc := range projResult.CoverageByFile {
		files = append(files, tree.FileCoverage{
			FilePath:     fc.FilePath,
			CoveredLines: fc.CoveredLines(),
			TotalLines:   fc.TotalLines(),
			Percent:      fc.Percent(),
		})
	}
	root := tree.BuildCoverageTree(files)
	if root == nil || len(root.Children) == 0 {
		return ""
	}
	items := make([]CoverageItem, 0, len(root.Children))
	for _, child := range root.Children {
		items = append(items, CoverageItem{
			Path:         child.Path,
			CoveredLines: child.CoveredLines,
			TotalLines:   child.TotalLines,
			Percent:      child.Percent,
		})
	}
	return CoverageBlock(items)
}
