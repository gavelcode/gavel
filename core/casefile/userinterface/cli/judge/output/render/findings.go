package render

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/platform/application/figures"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

type FindingItem struct {
	FilePath string
	Line     int
	Severity string
	Message  string
	Tool     string
	RuleID   string
	IsNew    bool
	IsBridge bool
}

type ViolationItem struct {
	Rule      string
	SourcePkg string
	TargetPkg string
	Message   string
	IsNew     bool
}

func FindingsBlock(findings []FindingItem) string {
	if len(findings) == 0 {
		return ""
	}

	grouped := groupByFile(findings)
	paths := sortedKeys(grouped)

	var builder strings.Builder
	builder.WriteString("\n")
	for _, path := range paths {
		fmt.Fprintf(&builder, "  %s\n", ui.Label.Render(path))
		items := grouped[path]
		slices.SortFunc(items, func(a, builder FindingItem) int {
			return cmp.Compare(a.Line, builder.Line)
		})
		for _, finding := range items {
			builder.WriteString(formatFinding(finding))
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

func ToolSummary(findings []FindingItem) string {
	if len(findings) == 0 {
		return ""
	}

	counts := make(map[string]int)
	for _, finding := range findings {
		name := finding.Tool
		if finding.IsBridge {
			name += " (bridge)"
		}
		counts[name]++
	}

	tools := make([]string, 0, len(counts))
	for t := range counts {
		tools = append(tools, t)
	}
	slices.Sort(tools)

	parts := make([]string, len(tools))
	for i, t := range tools {
		parts[i] = fmt.Sprintf("%s: %d", t, counts[t])
	}
	return fmt.Sprintf("  %s\n", ui.Dim.Render(strings.Join(parts, " · ")))
}

func ViolationsBlock(violations []ViolationItem) string {
	if len(violations) == 0 {
		return ""
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "  %s\n", ui.Label.Render("arch/violations"))
	for _, violation := range violations {
		arrow := violation.SourcePkg
		if violation.TargetPkg != "" {
			arrow = fmt.Sprintf("%s → %s", violation.SourcePkg, violation.TargetPkg)
		}
		newBadge := ""
		if violation.IsNew {
			newBadge = "  " + ui.Success.Render("NEW")
		}
		fmt.Fprintf(&builder, "    %-20s %s  %s%s\n",
			ui.Dim.Render(violation.Rule),
			arrow,
			ui.Dim.Render(violation.Message),
			newBadge,
		)
	}
	return builder.String()
}

func formatFinding(finding FindingItem) string {
	sevStyle := severityStyle(finding.Severity)
	ruleRef := ui.Dim.Render(fmt.Sprintf("%s:%s", finding.Tool, finding.RuleID))
	newBadge := ""
	if finding.IsNew {
		newBadge = "  " + ui.Success.Render("NEW")
	}
	bridgeBadge := ""
	if finding.IsBridge {
		bridgeBadge = "  " + ui.GoldBar.Render(evidencedto.BridgeLabel)
	}
	return fmt.Sprintf("    %6d  %-7s  %s  %s%s%s\n",
		finding.Line,
		sevStyle.Render(finding.Severity),
		finding.Message,
		ruleRef,
		bridgeBadge,
		newBadge,
	)
}

type ArchSummary struct {
	Compared bool
	Total    int
	Net      int
	New      int
	Fixed    int
	Existing int
}

func DeltaSummary(findingsCount int, findingsDelta int, coveragePercent float64, coverageDelta *float64, newCount, fixedCount, existingCount int, hasPrevious bool, notCompared string, arch ArchSummary) string {
	if !hasPrevious && !arch.Compared {
		return ""
	}

	var builder strings.Builder
	if hasPrevious {
		builder.WriteString(findingsLines(findingsCount, findingsDelta, coveragePercent, coverageDelta, newCount, fixedCount, existingCount, notCompared))
	}
	if arch.Compared {
		builder.WriteString(violationsLines(arch, notCompared))
	}
	return builder.String()
}

func findingsLines(findingsCount, findingsDelta int, coveragePercent float64, coverageDelta *float64, newCount, fixedCount, existingCount int, notCompared string) string {
	var builder strings.Builder
	if notCompared != "" {
		fmt.Fprintf(&builder, "  %s\n", ui.Dim.Render(fmt.Sprintf("%d findings, %d new (%s, so what was fixed is not known)", findingsCount, newCount, notCompared)))
	} else {
		fmt.Fprintf(&builder, "  %s\n", deltaLine("findings", findingsCount, findingsDelta, newCount, fixedCount))
	}
	if coverageDelta != nil {
		fmt.Fprintf(&builder, "  %s\n", ui.Dim.Render(coverageLine(coveragePercent, *coverageDelta)))
	} else if coveragePercent > 0 {
		fmt.Fprintf(&builder, "  %s\n", ui.Dim.Render("coverage: "+figures.Figure(coveragePercent).Text()))
	}
	if notCompared == "" {
		fmt.Fprintf(&builder, "  %s\n", ui.Dim.Render(fmt.Sprintf("%d new · %d fixed · %d existing", newCount, fixedCount, existingCount)))
	}
	return builder.String()
}

func violationsLines(arch ArchSummary, notCompared string) string {
	if notCompared != "" {
		return fmt.Sprintf("  %s\n", ui.Dim.Render(fmt.Sprintf("%d violations, %d new (%s, so what was fixed is not known)", arch.Total, arch.New, notCompared)))
	}
	return fmt.Sprintf("  %s\n  %s\n",
		deltaLine("violations", arch.Total, arch.Net, arch.New, arch.Fixed),
		ui.Dim.Render(fmt.Sprintf("%d new · %d fixed · %d existing (arch)", arch.New, arch.Fixed, arch.Existing)),
	)
}

func coverageLine(percent, change float64) string {
	moved := figures.Figure(change)
	return fmt.Sprintf("coverage: %s (%s%s)", figures.Figure(percent).Text(), moved.Direction().Arrow(), moved.Moved())
}

func deltaLine(label string, count, delta, introduced, fixed int) string {
	if delta == 0 && introduced == 0 && fixed == 0 {
		return ui.Dim.Render(fmt.Sprintf("%d %s (no change)", count, label))
	}
	if delta == 0 {
		return ui.Dim.Render(fmt.Sprintf("%d %s (no net change against the baseline)", count, label))
	}
	dir := "↓"
	style := ui.Success
	if delta > 0 {
		dir = "↑"
		style = ui.Error
	}
	return fmt.Sprintf("%d %s %s",
		count, label,
		style.Render(fmt.Sprintf("(%s%d against the baseline)", dir, abs(delta))),
	)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func severityStyle(severity string) lipgloss.Style {
	switch severity {
	case "error":
		return ui.Error
	case "warning":
		return ui.GoldBar
	default:
		return ui.Dim
	}
}

func groupByFile(findings []FindingItem) map[string][]FindingItem {
	grouped := make(map[string][]FindingItem)
	for _, finding := range findings {
		grouped[finding.FilePath] = append(grouped[finding.FilePath], finding)
	}
	return grouped
}

func sortedKeys(m map[string][]FindingItem) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
