package dossier

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type Dossier struct {
	contents          map[evidence.Subtype]evidence.Content
	findings          []finding.Finding
	bySubtype         map[evidence.Subtype][]string
	findingsSubmitted bool
}

func Of(held []evidence.Content) (Dossier, error) {
	made := Dossier{contents: make(map[evidence.Subtype]evidence.Content), bySubtype: make(map[evidence.Subtype][]string)}
	seen := make(map[string]struct{})
	for _, each := range held {
		subtype := each.Subtype()
		if existing, merged := made.contents[subtype]; merged {
			combined, err := existing.Merge(each)
			if err != nil {
				return Dossier{}, fmt.Errorf("merge %s evidence: %w", subtype, err)
			}
			made.contents[subtype] = combined
		} else {
			made.contents[subtype] = each
		}
		content, submitted := each.(finding.Content)
		if !submitted {
			continue
		}
		made.findingsSubmitted = true
		if _, filed := made.bySubtype[subtype]; !filed {
			made.bySubtype[subtype] = nil
		}
		for _, reported := range content.Findings() {
			fingerprint := reported.ID().Value()
			if _, duplicate := seen[fingerprint]; duplicate {
				continue
			}
			seen[fingerprint] = struct{}{}
			made.findings = append(made.findings, reported)
			made.bySubtype[subtype] = append(made.bySubtype[subtype], fingerprint)
		}
	}
	return made, nil
}

func (d Dossier) Content(subtype evidence.Subtype) (evidence.Content, bool) {
	content, present := d.contents[subtype]
	return content, present
}

func (d Dossier) Findings() []finding.Finding {
	return append([]finding.Finding(nil), d.findings...)
}

func (d Dossier) ToolFailures() []toolexecution.Failure {
	executions, ok := d.contents[evidence.SubtypeToolExecution].(toolexecution.Content)
	if !ok {
		return nil
	}
	return executions.Failures()
}

func (d Dossier) Standing() (standing.Standing, error) {
	violations := standing.UnknownViolations()
	if content, evaluated := d.contents[evidence.SubtypeArchitecture].(architecture.Content); evaluated {
		ids := content.DistinctIDs()
		former := make(map[string]string)
		for _, violation := range content.Violations() {
			if formerID, renamed := violation.FormerID(); renamed {
				former[violation.ID()] = formerID.String()
			}
		}
		violations = standing.KnownViolations(ids).FormerlyKnownAs(former)
	}
	observed := standing.Unmeasured()
	if content, measured := d.contents[evidence.SubtypeCoverage].(coverage.Content); measured {
		percent, err := standing.NewCoverage(content.Percent(), nil)
		if err != nil {
			return standing.Standing{}, fmt.Errorf("observed coverage: %w", err)
		}
		observed = percent
	}
	findings, err := d.observedFindings()
	if err != nil {
		return standing.Standing{}, err
	}
	seen := standing.New(findings, violations, observed)
	if len(d.ToolFailures()) > 0 {
		seen = seen.OfAnIncompleteAnalysis()
	}
	return seen, nil
}

func (d Dossier) observedFindings() (standing.Findings, error) {
	if !d.findingsSubmitted {
		return standing.UnknownFindings(), nil
	}
	filed, err := standing.KnownFindings(d.bySubtype)
	if err != nil {
		return standing.Findings{}, fmt.Errorf("file the observed findings: %w", err)
	}
	return filed, nil
}

func (d Dossier) OnlyWhatIsNew(compared comparison.Comparison) (Dossier, error) {
	narrowed := Dossier{
		contents:          make(map[evidence.Subtype]evidence.Content, len(d.contents)),
		findings:          d.findings,
		bySubtype:         d.bySubtype,
		findingsSubmitted: d.findingsSubmitted,
	}
	for subtype, content := range d.contents {
		switch typed := content.(type) {
		case finding.Content:
			filtered, err := onlyNewFindings(subtype, typed, compared)
			if err != nil {
				return Dossier{}, err
			}
			narrowed.contents[subtype] = filtered
		case architecture.Content:
			filtered, err := onlyNewViolations(typed, compared)
			if err != nil {
				return Dossier{}, err
			}
			narrowed.contents[subtype] = filtered
		default:
			narrowed.contents[subtype] = content
		}
	}
	return narrowed, nil
}

func onlyNewViolations(content architecture.Content, compared comparison.Comparison) (evidence.Content, error) {
	var filtered []architecture.Violation
	for _, violation := range content.Violations() {
		if compared.ViolationIsNew(violation.ID()) {
			filtered = append(filtered, violation)
		}
	}
	narrowed, err := architecture.NewContent(filtered)
	if err != nil {
		return nil, fmt.Errorf("new architecture content: %w", err)
	}
	return narrowed, nil
}

func onlyNewFindings(subtype evidence.Subtype, content finding.Content, compared comparison.Comparison) (evidence.Content, error) {
	var filtered []finding.Finding
	for _, each := range content.Findings() {
		if compared.FindingIsNew(each.ID()) {
			filtered = append(filtered, each)
		}
	}
	narrowed, err := finding.NewContent(subtype, filtered)
	if err != nil {
		return nil, fmt.Errorf("new %s content: %w", subtype, err)
	}
	return narrowed, nil
}
