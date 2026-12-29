package sarif

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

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
	Tool    tool     `json:"tool"`
	Results []result `json:"results"`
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

func Write(path string, findings []evidencedto.Finding) error {
	data, err := json.MarshalIndent(documentOf(findings), "", "  ")
	if err != nil {
		return fmt.Errorf("encode SARIF: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPermission); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	return os.WriteFile(path, data, filePermission)
}

func documentOf(findings []evidencedto.Finding) document {
	doc := document{Schema: schema, Version: version, Runs: []run{}}
	tools := make(map[string]int)
	seen := make(map[evidencedto.Finding]bool)
	ordered := slices.Clone(findings)
	slices.SortStableFunc(ordered, func(a, b evidencedto.Finding) int {
		if a.Tool != b.Tool {
			return compare(a.Tool, b.Tool)
		}
		return 0
	})
	for _, finding := range ordered {
		if seen[finding] {
			continue
		}
		seen[finding] = true
		index, known := tools[finding.Tool]
		if !known {
			index = len(doc.Runs)
			tools[finding.Tool] = index
			doc.Runs = append(doc.Runs, run{Tool: tool{Driver: driver{Name: finding.Tool, Rules: []rule{}}}, Results: []result{}})
		}
		current := &doc.Runs[index]
		if !slices.ContainsFunc(current.Tool.Driver.Rules, func(r rule) bool { return r.ID == finding.RuleID }) {
			current.Tool.Driver.Rules = append(current.Tool.Driver.Rules, rule{ID: finding.RuleID})
		}
		current.Results = append(current.Results, resultOf(finding))
	}
	return doc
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
	physical := physicalLocation{ArtifactLocation: artifactLocation{URI: filepath.ToSlash(finding.FilePath)}}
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
