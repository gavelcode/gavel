package json

import (
	encjson "encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/tree"
	"github.com/usegavel/gavel/core/platform/application/figures"
)

type rulingDTO struct {
	Subtype string `json:"subtype"`
	Passed  bool   `json:"passed"`
	Detail  string `json:"detail"`

	Evaluated bool   `json:"evaluated"`
	State     string `json:"state"`

	FailedForWhatIsNew bool `json:"failed_for_what_is_new"`
}

type findingDTO struct {
	Tool          string `json:"tool"`
	RuleID        string `json:"rule_id"`
	Severity      string `json:"severity"`
	FilePath      string `json:"file_path"`
	Line          int    `json:"line"`
	Message       string `json:"message"`
	FingerprintID string `json:"fingerprint"`
	Status        string `json:"status,omitempty"`
	Provenance    string `json:"provenance"`
}

type toolFailureDTO struct {
	Tool       string `json:"tool"`
	Reason     string `json:"reason"`
	Degraded   bool   `json:"degraded"`
	Provenance string `json:"provenance"`
}

type noteDTO struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

func toNoteDTOs(notes []judgeworkspace.Note) []noteDTO {
	out := make([]noteDTO, 0, len(notes))
	for _, note := range notes {
		out = append(out, noteDTO{Code: string(note.Code()), Text: note.Text()})
	}
	return out
}

type newnessDTO struct {
	FindingsCompared     bool   `json:"findings_compared"`
	FindingsComparison   string `json:"findings_comparison"`
	NewFindings          int    `json:"new_findings"`
	AcceptedFindings     int    `json:"accepted_findings"`
	ViolationsCompared   bool   `json:"violations_compared"`
	ViolationsComparison string `json:"violations_comparison"`
	NewViolations        int    `json:"new_violations"`
	AcceptedViolations   int    `json:"accepted_violations"`
}

func toNewnessDTO(newness judgeworkspace.Newness) newnessDTO {
	return newnessDTO{
		FindingsCompared:     newness.Findings == judgeworkspace.Compared,
		FindingsComparison:   newness.Findings.Key(),
		NewFindings:          newness.NewFindings,
		AcceptedFindings:     newness.AcceptedFindings,
		ViolationsCompared:   newness.Violations == judgeworkspace.Compared,
		ViolationsComparison: newness.Violations.Key(),
		NewViolations:        newness.NewViolations,
		AcceptedViolations:   newness.AcceptedViolations,
	}
}

type violationDTO struct {
	ID        string `json:"id"`
	Rule      string `json:"rule"`
	SourcePkg string `json:"source_pkg"`
	TargetPkg string `json:"target_pkg"`
	Message   string `json:"message"`
	Status    string `json:"status,omitempty"`
}

type deltaDTO struct {
	HasPrevious               bool     `json:"has_previous"`
	BaselineHasCoverageByFile bool     `json:"baseline_has_coverage_by_file"`
	NewCount                  int      `json:"new_count"`
	FixedCount                *int     `json:"fixed_count,omitempty"`
	WhyFixedUnknown           string   `json:"fixed_unknown_because,omitempty"`
	ExistingCount             int      `json:"existing_count"`
	FindingsDelta             *int     `json:"findings_delta,omitempty"`
	CoverageDelta             *float64 `json:"coverage_delta,omitempty"`
	CoverageNotCompared       string   `json:"coverage_not_compared,omitempty"`
	ViolationsDelta           *int     `json:"violations_delta,omitempty"`
	NewViolationsCount        int      `json:"new_violations_count,omitempty"`
	FixedViolationsCount      int      `json:"fixed_violations_count,omitempty"`
	ExistingViolationsCount   int      `json:"existing_violations_count,omitempty"`
}

type fileCoverageDTO struct {
	FilePath        string   `json:"file_path"`
	CoveredLines    int      `json:"covered_lines"`
	TotalLines      int      `json:"total_lines"`
	Percent         float64  `json:"percent"`
	Covered         []int    `json:"covered"`
	Uncovered       []int    `json:"uncovered"`
	PreviousPercent *float64 `json:"previous_percent,omitempty"`
	CoverageDelta   *float64 `json:"coverage_delta,omitempty"`
	IsNew           bool     `json:"is_new,omitempty"`
}

type projectDTO struct {
	Name                   string             `json:"name"`
	Verdict                string             `json:"verdict"`
	NotJudged              string             `json:"not_judged,omitempty"`
	JudgedBy               string             `json:"judged_by,omitempty"`
	GateFrom               string             `json:"gate_from,omitempty"`
	ServerURL              string             `json:"server_url,omitempty"`
	TargetFile             string             `json:"target_file,omitempty"`
	CommitSHA              string             `json:"commit_sha,omitempty"`
	Branch                 string             `json:"branch,omitempty"`
	StartedAt              string             `json:"started_at,omitempty"`
	FindingsCount          *int               `json:"findings_count,omitempty"`
	ViolationsCount        *int               `json:"violations_count,omitempty"`
	CoveragePercent        *float64           `json:"coverage_percent,omitempty"`
	NewCodeCoveragePercent *float64           `json:"new_code_coverage_percent,omitempty"`
	CoverageByFile         []fileCoverageDTO  `json:"coverage_by_file,omitempty"`
	Rulings                []rulingDTO        `json:"rulings"`
	Findings               []findingDTO       `json:"findings"`
	CoverageTree           *tree.CoverageNode `json:"coverage_tree,omitempty"`
	FindingsTree           *tree.FindingsNode `json:"findings_tree,omitempty"`
	Violations             []violationDTO     `json:"violations,omitempty"`
	Delta                  *deltaDTO          `json:"delta,omitempty"`
	Newness                *newnessDTO        `json:"newness,omitempty"`
	BuildWarning           string             `json:"build_warning,omitempty"`
	CoverageWarning        string             `json:"coverage_warning,omitempty"`
	CoverageIncomplete     bool               `json:"coverage_incomplete"`
	UnanalyzedTools        []string           `json:"unanalyzed_tools,omitempty"`
	ReportedTools          []string           `json:"reported_tools"`
	NobodyLooked           bool               `json:"nobody_looked"`
	ToolFailures           []toolFailureDTO   `json:"tool_failures,omitempty"`
	AnalysisIncomplete     bool               `json:"analysis_incomplete"`
	Notes                  []noteDTO          `json:"notes"`
}

type responseDTO struct {
	Projects       []projectDTO   `json:"projects"`
	NoTargetBuilds *fileAnswerDTO `json:"no_target_builds,omitempty"`
	NobodyAnalyses *fileAnswerDTO `json:"nobody_analyses,omitempty"`
	Skipped        []skippedDTO   `json:"skipped,omitempty"`
}

type skippedDTO struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type fileAnswerDTO struct {
	File    string `json:"file"`
	Message string `json:"message"`
}

func WriteNoTargetBuilds(writer io.Writer, file, message string) error {
	return writeFileAnswer(writer, file, responseDTO{Projects: []projectDTO{}, NoTargetBuilds: &fileAnswerDTO{File: file, Message: message}})
}

func WriteNobodyAnalyses(writer io.Writer, file, message string) error {
	return writeFileAnswer(writer, file, responseDTO{Projects: []projectDTO{}, NobodyAnalyses: &fileAnswerDTO{File: file, Message: message}})
}

func writeFileAnswer(writer io.Writer, file string, answer responseDTO) error {
	enc := encjson.NewEncoder(writer)
	enc.SetIndent("", "  ")
	if err := enc.Encode(answer); err != nil {
		return fmt.Errorf("write the answer for %s: %w", file, err)
	}
	return nil
}

func Write(writer io.Writer, results []judgeworkspace.ProjectResult, skipped []judgeworkspace.SkippedProject) error {
	projects := make([]projectDTO, 0, len(results))
	for _, result := range results {
		projects = append(projects, toProjectDTO(result))
	}

	enc := encjson.NewEncoder(writer)
	enc.SetIndent("", "  ")
	answer := responseDTO{Projects: projects}
	for _, each := range skipped {
		answer.Skipped = append(answer.Skipped, skippedDTO{Name: each.Name, Reason: each.Reason})
	}
	if err := enc.Encode(answer); err != nil {
		return fmt.Errorf("write the projects: %w", err)
	}
	return nil
}

func toProjectDTO(result judgeworkspace.ProjectResult) projectDTO {
	if !result.Judged() {
		return notJudgedDTO(result)
	}
	var covPct *float64
	if result.CoverageMeasured() {
		covPct = &result.CoveragePercent
	}
	judgedBy := result.JudgedBy
	if judgedBy == "" {
		judgedBy = judgeworkspace.JudgedByLocal
	}
	return projectDTO{
		Name:                   result.Name,
		Verdict:                result.Verdict,
		JudgedBy:               judgedBy,
		GateFrom:               gateFromOf(result),
		ServerURL:              result.ServerURL,
		TargetFile:             result.TargetFile,
		CommitSHA:              result.CommitSHA,
		Branch:                 result.Branch,
		StartedAt:              startedAtOf(result),
		FindingsCount:          &result.FindingsCount,
		ViolationsCount:        &result.ViolationsCount,
		CoveragePercent:        covPct,
		NewCodeCoveragePercent: newCodePercent(result),
		CoverageByFile:         toFileCoverageDTOs(result),
		CoverageTree:           buildCoverageTree(result),
		FindingsTree:           buildFindingsTree(result),
		Rulings:                toRulingDTOs(result.Rulings),
		Findings:               toFindingDTOs(result),
		Violations:             toViolationDTOs(result),
		Delta:                  toDeltaDTO(result),
		Newness:                newness(result),
		BuildWarning:           result.BuildWarning,
		CoverageWarning:        result.CoverageWarning(),
		CoverageIncomplete:     result.CoverageIncomplete(),
		UnanalyzedTools:        result.UnanalyzedTools,
		ReportedTools:          reportedToolsOf(result),
		NobodyLooked:           result.NobodyLooked(),
		ToolFailures:           toToolFailureDTOs(result.ToolFailures),
		AnalysisIncomplete:     result.AnalysisIncomplete(),
		Notes:                  toNoteDTOs(result.Notes()),
	}
}

func notJudgedDTO(result judgeworkspace.ProjectResult) projectDTO {
	return projectDTO{
		Name:               result.Name,
		Verdict:            result.Verdict,
		NotJudged:          result.NotJudged,
		TargetFile:         result.TargetFile,
		CommitSHA:          result.CommitSHA,
		Branch:             result.Branch,
		StartedAt:          startedAtOf(result),
		Rulings:            []rulingDTO{},
		Findings:           []findingDTO{},
		ReportedTools:      []string{},
		NobodyLooked:       result.NobodyLooked(),
		AnalysisIncomplete: result.AnalysisIncomplete(),
		Notes:              toNoteDTOs(result.Notes()),
	}
}

func startedAtOf(result judgeworkspace.ProjectResult) string {
	if result.StartedAt.IsZero() {
		return ""
	}
	return result.StartedAt.UTC().Format(time.RFC3339)
}

func newness(result judgeworkspace.ProjectResult) *newnessDTO {
	dto := toNewnessDTO(result.Newness)
	return &dto
}

func toFileCoverageDTOs(result judgeworkspace.ProjectResult) []fileCoverageDTO {
	if !result.CoverageMeasured() {
		return nil
	}
	previous := previousPercents(result.PreviousCoverageByFile)
	out := make([]fileCoverageDTO, 0, len(result.CoverageByFile))
	for _, fileCov := range result.CoverageByFile {
		dto := fileCoverageDTO{
			FilePath:     fileCov.FilePath,
			CoveredLines: fileCov.CoveredLines(),
			TotalLines:   fileCov.TotalLines(),
			Percent:      fileCov.Percent(),
			Covered:      fileCov.Covered,
			Uncovered:    fileCov.Uncovered,
		}
		applyCoverageDiff(&dto, len(previous) > 0, previous)
		out = append(out, dto)
	}
	return out
}

func applyCoverageDiff(dto *fileCoverageDTO, hasPrevious bool, previous map[string]float64) {
	if !hasPrevious {
		return
	}
	prev, ok := previous[dto.FilePath]
	if !ok {
		dto.IsNew = true
		return
	}
	delta := figures.Figure(dto.Percent).Minus(figures.Figure(prev)).Float()
	dto.PreviousPercent = &prev
	dto.CoverageDelta = &delta
}

func previousPercents(entries []evidencedto.FileCoverage) map[string]float64 {
	out := make(map[string]float64, len(entries))
	for _, entry := range entries {
		out[entry.FilePath] = entry.Percent()
	}
	return out
}

func toRulingDTOs(rulings []finalize.RulingView) []rulingDTO {
	out := make([]rulingDTO, 0, len(rulings))
	for _, ruling := range rulings {
		out = append(out, rulingDTO{
			Subtype: ruling.Subtype,
			Passed:  ruling.Passed,
			Detail:  ruling.Detail,

			Evaluated: !ruling.WasNotEvaluated(),
			State:     ruling.State,

			FailedForWhatIsNew: ruling.FailedForWhatIsNew,
		})
	}
	return out
}

func toFindingDTOs(result judgeworkspace.ProjectResult) []findingDTO {
	out := make([]findingDTO, 0, len(result.Findings))
	for _, finding := range result.Findings {
		out = append(out, findingDTO{
			Tool:          finding.Tool,
			RuleID:        finding.RuleID,
			Severity:      finding.Severity,
			FilePath:      finding.FilePath,
			Line:          finding.Line,
			Message:       finding.Message,
			FingerprintID: finding.FingerprintID,
			Status:        result.FindingStatus(finding.FingerprintID),
			Provenance:    provenanceOrCatalog(finding.Provenance),
		})
	}
	return out
}

func toViolationDTOs(result judgeworkspace.ProjectResult) []violationDTO {
	out := make([]violationDTO, 0, len(result.Violations))
	for _, violation := range result.Violations {
		out = append(out, violationDTO{
			ID:        violation.ID(),
			Rule:      violation.Rule,
			SourcePkg: violation.SourcePkg,
			TargetPkg: violation.TargetPkg,
			Message:   violation.Message,
			Status:    result.ViolationStatus(violation),
		})
	}
	return out
}

func buildCoverageTree(result judgeworkspace.ProjectResult) *tree.CoverageNode {
	if !result.CoverageMeasured() {
		return nil
	}
	files := make([]tree.FileCoverage, 0, len(result.CoverageByFile))
	for _, fileCov := range result.CoverageByFile {
		files = append(files, tree.FileCoverage{
			FilePath:     fileCov.FilePath,
			CoveredLines: fileCov.CoveredLines(),
			TotalLines:   fileCov.TotalLines(),
			Percent:      fileCov.Percent(),
		})
	}
	return tree.BuildCoverageTree(files)
}

func buildFindingsTree(result judgeworkspace.ProjectResult) *tree.FindingsNode {
	if len(result.Findings) == 0 {
		return nil
	}
	inputs := make([]tree.FindingInput, 0, len(result.Findings))
	for _, finding := range result.Findings {
		inputs = append(inputs, tree.FindingInput{
			FilePath: finding.FilePath,
			Severity: finding.Severity,
		})
	}
	return tree.BuildFindingsTree(inputs)
}

func toDeltaDTO(result judgeworkspace.ProjectResult) *deltaDTO {
	if !result.Delta.HasPrevious && !result.Delta.HasArchPrevious {
		return nil
	}
	fixed := &result.Delta.FixedCount
	if result.Delta.WhyFixedUnknown != "" {
		fixed = nil
	}
	return &deltaDTO{
		HasPrevious:               result.Delta.HasPrevious,
		BaselineHasCoverageByFile: result.BaselineHasCoverageByFile,
		NewCount:                  result.Delta.NewCount,
		FixedCount:                fixed,
		WhyFixedUnknown:           result.Delta.WhyFixedUnknown,
		ExistingCount:             result.Delta.ExistingCount,
		FindingsDelta:             result.Delta.FindingsChange(),
		CoverageDelta:             result.Delta.CoverageDelta,
		CoverageNotCompared:       result.Delta.CoverageNotCompared,
		ViolationsDelta:           result.Delta.ViolationsChange(),
		NewViolationsCount:        result.Delta.NewViolationsCount,
		FixedViolationsCount:      result.Delta.FixedViolationsCount,
		ExistingViolationsCount:   result.Delta.ExistingViolationsCount,
	}
}

func reportedToolsOf(result judgeworkspace.ProjectResult) []string {
	if result.ReportedTools == nil {
		return []string{}
	}
	return result.ReportedTools
}

func newCodePercent(result judgeworkspace.ProjectResult) *float64 {
	if !result.NewCodeMeasured {
		return nil
	}
	return &result.NewCodeCoveragePercent
}

func gateFromOf(result judgeworkspace.ProjectResult) string {
	if result.GateFrom == "" {
		return preparegate.FromGavelYaml
	}
	return result.GateFrom
}

func provenanceOrCatalog(provenance string) string {
	if provenance == "" {
		return "catalog"
	}
	return provenance
}

func toToolFailureDTOs(failures []evidencedto.ToolFailure) []toolFailureDTO {
	out := make([]toolFailureDTO, 0, len(failures))
	for _, failed := range failures {
		out = append(out, toolFailureDTO{
			Tool:       failed.Tool,
			Reason:     failed.Reason,
			Degraded:   failed.Degraded,
			Provenance: provenanceOrCatalog(failed.Provenance),
		})
	}
	return out
}
