package console

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	outputjson "github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/lcov"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/render"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/sarif"
)

type Mode struct {
	JSON      bool
	Absolute  bool
	Summary   bool
	SARIFPath string
	LCOVPath  string
}

const (
	lcovDirPermission  = 0o755
	lcovFilePermission = 0o644
)

func summariesOf(results []judgeworkspace.ProjectResult) []render.ProjectSummary {
	summaries := make([]render.ProjectSummary, 0, len(results))
	for _, projResult := range results {
		summaries = append(summaries, render.ProjectSummary{
			Name:        projResult.Name,
			Verdict:     projResult.Verdict,
			Findings:    projResult.FindingsCount,
			NewFindings: projResult.Newness.NewFindings,
			Coverage:    projResult.CoveragePercent,
			Violations:  projResult.Newness.TotalViolations,

			NewViolations:        projResult.Newness.NewViolations,
			ArchitectureMeasured: projResult.ArchitectureCollected,
			NotCompared:          notComparedOf(projResult.Newness),

			NotJudged: !projResult.Judged(),

			CoverageDisplay: coverageDisplay(projResult),
		})
	}
	return summaries
}

func warnGateAdopted(stderr io.Writer, results []judgeworkspace.ProjectResult) error {
	for _, projResult := range results {
		if !projResult.GateAdopted {
			continue
		}
		if _, err := fmt.Fprintln(stderr, "warning: "+render.GateAdoptedText(projResult.Name)); err != nil {
			return fmt.Errorf("write warning: %w", err)
		}
	}
	return nil
}

func emitResults(writer io.Writer, results []judgeworkspace.ProjectResult, skipped []judgeworkspace.SkippedProject, mode Mode, startedAt time.Time) error {
	if mode.JSON {
		if err := outputjson.Write(writer, results, skipped); err != nil {
			return fmt.Errorf("write the JSON answer: %w", err)
		}
		return nil
	}
	if len(results) == 0 && len(skipped) > 0 {
		if _, err := fmt.Fprintln(writer, "Nothing was looked at: every project was skipped, see the warnings."); err != nil {
			return fmt.Errorf("write the answer: %w", err)
		}
		return nil
	}
	elapsed := time.Since(startedAt)
	for _, projResult := range results {
		if !mode.Summary {
			if _, err := fmt.Fprint(writer, render.Findings(projResult)); err != nil {
				return fmt.Errorf("write the findings: %w", err)
			}
			if _, err := fmt.Fprint(writer, render.CoverageSummary(projResult)); err != nil {
				return fmt.Errorf("write the coverage summary: %w", err)
			}
		}
		for _, note := range projResult.Notes() {
			if _, err := fmt.Fprint(writer, render.Note(note.Text())); err != nil {
				return fmt.Errorf("write a note: %w", err)
			}
		}
		if !projResult.Judged() {
			if _, err := fmt.Fprint(writer, render.NotJudgedVerdict(projResult.Name, elapsed)); err != nil {
				return fmt.Errorf("write the verdict: %w", err)
			}
			continue
		}
		if _, err := fmt.Fprint(writer, render.JudgeVerdict(projResult.Verdict, projResult.Name, countsOf(projResult), projResult.CoveragePercent, coverageDisplay(projResult), elapsed)); err != nil {
			return fmt.Errorf("write the verdict: %w", err)
		}
		if _, err := fmt.Fprint(writer, render.DeltaSummary(projResult.FindingsCount, projResult.Delta.FindingsDelta, projResult.MeasuredCoverage(), projResult.Delta.CoverageDelta, projResult.Delta.NewCount, projResult.Delta.FixedCount, projResult.Delta.ExistingCount, projResult.Delta.HasPreviousFindings, projResult.Delta.WhyFixedUnknown, archSummaryOf(projResult))); err != nil {
			return fmt.Errorf("write the delta summary: %w", err)
		}
		for i, rl := range projResult.Rulings {
			last := i == len(projResult.Rulings)-1
			if _, err := fmt.Fprint(writer, rulingLine(rl, last)); err != nil {
				return fmt.Errorf("write a ruling: %w", err)
			}
		}
		if _, err := fmt.Fprint(writer, judgedLine(projResult)); err != nil {
			return fmt.Errorf("write the judged line: %w", err)
		}
		if projResult.GateAdopted {
			if _, err := fmt.Fprint(writer, render.GateAdopted(projResult.Name)); err != nil {
				return fmt.Errorf("write the gate adoption notice: %w", err)
			}
		}
		if projResult.FirstRun {
			if _, err := fmt.Fprint(writer, render.FirstRunHint()); err != nil {
				return fmt.Errorf("write the first run hint: %w", err)
			}
		}
	}
	return nil
}

func notComparedOf(newness judgeworkspace.Newness) string {
	if newness.Findings == judgeworkspace.AbsoluteRun {
		return newness.Findings.String()
	}
	return ""
}

func countsOf(result judgeworkspace.ProjectResult) render.Counts {
	return render.Counts{
		Findings:      result.FindingsCount,
		NewFindings:   result.Newness.NewFindings,
		Violations:    result.Newness.TotalViolations,
		NewViolations: result.Newness.NewViolations,
		NotCompared:   notComparedOf(result.Newness),
	}
}

func judgedLine(result judgeworkspace.ProjectResult) string {
	if result.JudgedBy == judgeworkspace.JudgedByServer && result.GateFrom != preparegate.FromNone {
		return render.JudgedByServer(result.ServerURL)
	}
	return render.JudgedWithGate(result.Name, result.GateFrom, result.ServerURL)
}

func coverageDisplay(result judgeworkspace.ProjectResult) render.CoverageDisplay {
	switch {
	case result.CoverageSkipped:
		return render.CoverageOmitted
	case result.NoCoverageData:
		return render.CoverageMissing
	}
	return render.CoverageShown
}

func emitSARIF(writer io.Writer, results []judgeworkspace.ProjectResult, mode Mode) error {
	if mode.SARIFPath == "" {
		return nil
	}
	var report sarif.Report
	for _, r := range results {
		report.Findings = append(report.Findings, r.Findings...)
		report.ToolFailures = append(report.ToolFailures, r.ToolFailures...)
		for _, reported := range r.ReportedTools {
			if !slices.Contains(report.ReportedTools, reported) {
				report.ReportedTools = append(report.ReportedTools, reported)
			}
		}
	}
	if err := sarif.Write(mode.SARIFPath, report); err != nil {
		return fmt.Errorf("write SARIF output: %w", err)
	}
	if !mode.JSON {
		if _, err := fmt.Fprintf(writer, "\n  SARIF report written to %s\n", mode.SARIFPath); err != nil {
			return fmt.Errorf("write the SARIF notice: %w", err)
		}
	}
	return nil
}

func emitLCOV(writer io.Writer, results []judgeworkspace.ProjectResult, mode Mode) error {
	if mode.LCOVPath == "" {
		return nil
	}
	var files []evidencedto.FileCoverage
	for _, r := range results {
		files = append(files, r.CoverageByFile...)
	}
	merged := lcov.Of(files)
	if len(merged) == 0 {
		return nil
	}
	if err := writeLCOV(mode.LCOVPath, merged); err != nil {
		return fmt.Errorf("write LCOV output: %w", err)
	}
	if !mode.JSON {
		if _, err := fmt.Fprintf(writer, "\n  LCOV report written to %s\n", mode.LCOVPath); err != nil {
			return fmt.Errorf("write the LCOV notice: %w", err)
		}
	}
	return nil
}

func writeLCOV(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), lcovDirPermission); err != nil {
		return fmt.Errorf("create lcov directory: %w", err)
	}
	if err := os.WriteFile(path, data, lcovFilePermission); err != nil {
		return fmt.Errorf("write lcov file %s: %w", path, err)
	}
	return nil
}

func rulingLine(ruling finalize.RulingView, last bool) string {
	if ruling.WasNotEvaluated() {
		return render.RulingNotEvaluatedLine(ruling.Subtype, last)
	}
	return render.RulingLine(ruling.Subtype, ruling.Passed, ruling.Detail, last)
}

func archSummaryOf(result judgeworkspace.ProjectResult) render.ArchSummary {
	return render.ArchSummary{
		Compared: result.Delta.HasArchPrevious,
		Total:    result.Newness.TotalViolations,
		Net:      result.Delta.ViolationsDelta,
		New:      result.Delta.NewViolationsCount,
		Fixed:    result.Delta.FixedViolationsCount,
		Existing: result.Delta.ExistingViolationsCount,
	}
}

func Closing(writer io.Writer, results []judgeworkspace.ProjectResult, mode Mode, startedAt time.Time) error {
	if err := emitSARIF(writer, results, mode); err != nil {
		return err
	}
	if err := emitLCOV(writer, results, mode); err != nil {
		return err
	}
	if !mode.JSON && len(results) > 1 {
		if _, err := fmt.Fprint(writer, render.SummaryTable(summariesOf(results), time.Since(startedAt))); err != nil {
			return fmt.Errorf("write the summary table: %w", err)
		}
	}
	return nil
}
