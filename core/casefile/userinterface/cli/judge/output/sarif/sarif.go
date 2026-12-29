package sarif

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

const (
	dirPermission  = 0o755
	filePermission = 0o644

	schema       = "https://raw.githubusercontent.com/oasis-tcs/sarif-spec/main/sarif-2.1/schema/sarif-schema-2.1.0.json"
	version      = "2.1.0"
	fingerprint  = "gavel/v1"
	levelError   = "error"
	levelWarning = "warning"
	levelNote    = "note"
)

type document struct {
	Schema  string `json:"$schema"`
	Version string `json:"version"`
	Runs    []run  `json:"runs"`
}

type run struct {
	Tool        tool         `json:"tool"`
	Invocations []invocation `json:"invocations,omitempty"`
	Results     []result     `json:"results"`
}

type invocation struct {
	ExecutionSuccessful bool           `json:"executionSuccessful"`
	Notifications       []notification `json:"toolExecutionNotifications"`
}

type notification struct {
	Level   string  `json:"level"`
	Message message `json:"message"`
}

type Report struct {
	Findings      []evidencedto.Finding
	ReportedTools []string
	ToolFailures  []evidencedto.ToolFailure
}

type tool struct {
	Driver driver `json:"driver"`
}

type driver struct {
	Name  string `json:"name"`
	Rules []rule `json:"rules"`
}

type rule struct {
	ID string `json:"id"`
}

type result struct {
	RuleID              string            `json:"ruleId"`
	Level               string            `json:"level"`
	Message             message           `json:"message"`
	Locations           []location        `json:"locations"`
	PartialFingerprints map[string]string `json:"partialFingerprints,omitempty"`
}

type message struct {
	Text string `json:"text"`
}

type location struct {
	PhysicalLocation physicalLocation `json:"physicalLocation"`
}

type physicalLocation struct {
	ArtifactLocation artifactLocation `json:"artifactLocation"`
	Region           *region          `json:"region,omitempty"`
}

type artifactLocation struct {
	URI string `json:"uri"`
}

type region struct {
	StartLine int `json:"startLine"`
}

func Write(path string, report Report) error {
	data, err := json.MarshalIndent(documentOf(report), "", "  ")
	if err != nil {
		return fmt.Errorf("encode SARIF: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPermission); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	if err := os.WriteFile(path, data, filePermission); err != nil {
		return fmt.Errorf("write SARIF file %s: %w", path, err)
	}
	return nil
}

func documentOf(report Report) document {
	doc := document{Schema: schema, Version: version, Runs: []run{}}
	names := namesOf(report)
	tools := make(map[string]int)
	runFor := func(name string) *run {
		index, known := tools[name]
		if !known {
			index = len(doc.Runs)
			tools[name] = index
			doc.Runs = append(doc.Runs, run{Tool: tool{Driver: driver{Name: name, Rules: []rule{}}}, Results: []result{}})
		}
		return &doc.Runs[index]
	}
	for _, name := range names {
		runFor(name)
	}
	seen := make(map[evidencedto.Finding]bool)
	for _, finding := range report.Findings {
		if seen[finding] {
			continue
		}
		seen[finding] = true
		current := runFor(nameOf(names, finding.Tool))
		if !slices.ContainsFunc(current.Tool.Driver.Rules, func(r rule) bool { return r.ID == finding.RuleID }) {
			current.Tool.Driver.Rules = append(current.Tool.Driver.Rules, rule{ID: finding.RuleID})
		}
		current.Results = append(current.Results, resultOf(finding))
	}
	for _, failure := range report.ToolFailures {
		current := runFor(nameOf(names, failure.Tool))
		if len(current.Invocations) == 0 {
			current.Invocations = []invocation{{ExecutionSuccessful: true, Notifications: []notification{}}}
		}
		level := levelError
		if failure.Degraded {
			level = levelWarning
		} else {
			current.Invocations[0].ExecutionSuccessful = false
		}
		current.Invocations[0].Notifications = append(current.Invocations[0].Notifications, notification{Level: level, Message: message{Text: failure.Reason}})
	}
	slices.SortStableFunc(doc.Runs, func(a, b run) int { return compare(a.Tool.Driver.Name, b.Tool.Driver.Name) })
	return doc
}

func namesOf(report Report) []string {
	names := slices.Clone(report.ReportedTools)
	for _, failure := range report.ToolFailures {
		if nameOf(names, failure.Tool) == failure.Tool && !slices.Contains(names, failure.Tool) {
			names = append(names, failure.Tool)
		}
	}
	return names
}

func nameOf(names []string, tool string) string {
	for _, name := range names {
		if strings.EqualFold(name, tool) {
			return name
		}
	}
	return tool
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func resultOf(finding evidencedto.Finding) result {
	physical := physicalLocation{ArtifactLocation: artifactLocation{URI: uriOf(finding.FilePath)}}
	if finding.Line > 0 {
		physical.Region = &region{StartLine: finding.Line}
	}
	out := result{
		RuleID:    finding.RuleID,
		Level:     levelOf(finding.Severity),
		Message:   message{Text: finding.Message},
		Locations: []location{{PhysicalLocation: physical}},
	}
	if finding.FingerprintID != "" {
		out.PartialFingerprints = map[string]string{fingerprint: finding.FingerprintID}
	}
	return out
}

func levelOf(severity string) string {
	switch severity {
	case levelError:
		return levelError
	case levelWarning:
		return levelWarning
	}
	return levelNote
}

func uriOf(path string) string {
	relative := strings.TrimLeft(filepath.ToSlash(path), "/")
	return (&url.URL{Path: relative}).String()
}
