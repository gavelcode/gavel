package promises

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

type outcome int

const (
	passed outcome = iota
	failed
	skipped
)

type test struct {
	name    string
	outcome outcome
}

var goTestLine = regexp.MustCompile(`(?m)^\s*--- (PASS|FAIL|SKIP): (\S+)`)

type playwrightResult struct {
	Status string `json:"status"`
}

type playwrightTest struct {
	Status  string             `json:"status"`
	Results []playwrightResult `json:"results"`
}

type playwrightSpec struct {
	Title string           `json:"title"`
	Tests []playwrightTest `json:"tests"`
}

type playwrightSuite struct {
	Specs  []playwrightSpec  `json:"specs"`
	Suites []playwrightSuite `json:"suites"`
}

type playwrightReport struct {
	Suites []playwrightSuite `json:"suites"`
}

func goTestOutcome(word string) outcome {
	switch word {
	case "PASS":
		return passed
	case "SKIP":
		return skipped
	}
	return failed
}

func parseGoTest(data []byte) []test {
	matches := goTestLine.FindAllStringSubmatch(string(data), -1)
	tests := make([]test, 0, len(matches))
	for _, match := range matches {
		tests = append(tests, test{name: match[2], outcome: goTestOutcome(match[1])})
	}
	return tests
}

func playwrightOutcome(status string) outcome {
	switch status {
	case "passed", "expected", "flaky":
		return passed
	case "skipped":
		return skipped
	}
	return failed
}

func (spec playwrightSpec) tests() []test {
	out := make([]test, 0, len(spec.Tests))
	for _, run := range spec.Tests {
		status := run.Status
		if len(run.Results) > 0 {
			status = run.Results[len(run.Results)-1].Status
		}
		out = append(out, test{name: spec.Title, outcome: playwrightOutcome(status)})
	}
	return out
}

func (suite playwrightSuite) tests() []test {
	var out []test
	for _, spec := range suite.Specs {
		out = append(out, spec.tests()...)
	}
	for _, inner := range suite.Suites {
		out = append(out, inner.tests()...)
	}
	return out
}

func parsePlaywright(file string, data []byte) ([]test, []string) {
	var report playwrightReport
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, []string{fmt.Sprintf("%s is not a valid Playwright report (%v): run the suite with the json reporter", file, err)}
	}
	return playwrightSuite{Suites: report.Suites}.tests(), nil
}

func readResults(file string) ([]test, []string) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, []string{fmt.Sprintf("%s cannot be read: %v: check the path", file, err)}
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, []string{file + " is empty: run the suite again and keep its output"}
	}
	var tests []test
	if strings.HasPrefix(trimmed, "{") {
		var problems []string
		tests, problems = parsePlaywright(file, []byte(trimmed))
		if len(problems) > 0 {
			return nil, problems
		}
	} else {
		tests = parseGoTest(data)
	}
	if len(tests) == 0 {
		return nil, []string{file + " holds no test: run the suite with go test -v or the Playwright json reporter"}
	}
	return tests, nil
}
