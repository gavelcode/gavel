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
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Submission struct {
	source  evidence.Source
	content evidence.Content
}

func Submitted(source evidence.Source, content evidence.Content) Submission {
	return Submission{source: source, content: content}
}

type Dossier struct {
	contents      map[evidence.Subtype]evidence.Content
	findings      []finding.Finding
	bySubtype     map[evidence.Subtype][]string
	origins       map[string]standing.Origin
	violationFrom map[string]standing.Origin
	submittedBy   map[evidence.Subtype][]evidence.Source
	architectedBy []evidence.Source
	scope         projectvo.Scope
	notLookedAt   []standing.Origin
}

func (d Dossier) LookingAt(scope projectvo.Scope) Dossier {
	d.scope = scope
	return d
}

func (d Dossier) NotLookingAt(places []standing.Origin) Dossier {
	d.notLookedAt = append([]standing.Origin(nil), places...)
	return d
}

func Of(submissions []Submission) (Dossier, error) {
	made := Dossier{
		contents:      make(map[evidence.Subtype]evidence.Content),
		bySubtype:     make(map[evidence.Subtype][]string),
		origins:       make(map[string]standing.Origin),
		violationFrom: make(map[string]standing.Origin),
		submittedBy:   make(map[evidence.Subtype][]evidence.Source),
	}
	var reported []finding.Finding
	filings := make(map[string]filing)
	for _, submission := range submissions {
		each := submission.content
		subtype := each.Subtype()
		if architected, isArchitecture := each.(architecture.Content); isArchitecture {
			made.architectedBy = appendOnce(made.architectedBy, submission.source)
			for _, violation := range architected.Violations() {
				directory, _ := violation.SourceDirectory()
				made.violationFrom[violation.ID()] = earlierOf(made.violationFrom, violation.ID(), standing.NewOrigin(submission.source, directory))
			}
		}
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
		if _, filed := made.bySubtype[subtype]; !filed {
			made.bySubtype[subtype] = nil
		}
		made.submittedBy[subtype] = appendOnce(made.submittedBy[subtype], submission.source)
		for _, found := range content.Findings() {
			fingerprint := found.ID().Value()
			candidate := filing{subtype: subtype, origin: standing.NewOrigin(submission.source, found.FilePath())}
			if held, filed := filings[fingerprint]; !filed || candidate.precedes(held) {
				filings[fingerprint] = candidate
				made.origins[fingerprint] = candidate.origin
			}
			reported = append(reported, found)
		}
	}
	made.findings = finding.Distinct(reported)
	for _, listed := range made.findings {
		fingerprint := listed.ID().Value()
		subtype := filings[fingerprint].subtype
		made.bySubtype[subtype] = append(made.bySubtype[subtype], fingerprint)
	}
	return made, nil
}

func earlierOf(held map[string]standing.Origin, key string, candidate standing.Origin) standing.Origin {
	current, filed := held[key]
	if !filed || originPrecedes(candidate, current) {
		return candidate
	}
	return current
}

type filing struct {
	subtype evidence.Subtype
	origin  standing.Origin
}

func (candidate filing) precedes(held filing) bool {
	if candidate.subtype != held.subtype {
		return candidate.subtype.String() < held.subtype.String()
	}
	return originPrecedes(candidate.origin, held.origin)
}

func originPrecedes(candidate, current standing.Origin) bool {
	candidateSource, _ := candidate.Source()
	currentSource, _ := current.Source()
	if candidateSource.String() != currentSource.String() {
		return candidateSource.String() < currentSource.String()
	}
	candidatePlace, _ := candidate.Place()
	currentPlace, _ := current.Place()
	return candidatePlace < currentPlace
}

func appendOnce(sources []evidence.Source, source evidence.Source) []evidence.Source {
	for _, held := range sources {
		if held.Equal(source) {
			return sources
		}
	}
	return append(sources, source)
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

func (d Dossier) placesInScope(origins map[string]standing.Origin, within func(string) bool) map[string]standing.Origin {
	if d.scope.Pattern().IsZero() {
		return origins
	}
	kept := make(map[string]standing.Origin, len(origins))
	for key, origin := range origins {
		if place, known := origin.Place(); known && !within(place) {
			origin = origin.WithoutPlace()
		}
		kept[key] = origin
	}
	return kept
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
		violations = standing.KnownViolations(ids).FormerlyKnownAs(former).WithOrigins(d.placesInScope(d.violationFrom, d.scope.HasPackage)).SubmittedBy(d.architectedBy)
	}
	observed := standing.Unmeasured()
	if content, held := d.contents[evidence.SubtypeCoverage].(coverage.Content); held && content.Measured() {
		percent, err := standing.NewCoverage(content.Percent(), nil)
		if err != nil {
			return standing.Standing{}, fmt.Errorf("observed coverage: %w", err)
		}
		observed = percent
		if !d.scope.Pattern().IsZero() {
			observed = observed.MeasuredOver(d.scope)
		}
	}
	findings, err := standing.KnownFindings(d.bySubtype)
	if err != nil {
		return standing.Standing{}, fmt.Errorf("file the observed findings: %w", err)
	}
	seen := standing.New(findings.WithOrigins(d.placesInScope(d.origins, d.scope.HasFile)).SubmittedBy(d.submittedBy), violations, observed).LookingAt(d.scope).NotLookingAt(d.notLookedAt)
	if len(d.ToolFailures()) > 0 {
		seen = seen.OfAnIncompleteAnalysis()
	}
	return seen, nil
}

func (d Dossier) OnlyWhatIsNew(compared comparison.Comparison) (Dossier, error) {
	narrowed := Dossier{
		contents:      make(map[evidence.Subtype]evidence.Content, len(d.contents)),
		findings:      d.findings,
		bySubtype:     d.bySubtype,
		origins:       d.origins,
		violationFrom: d.violationFrom,
		submittedBy:   d.submittedBy,
		architectedBy: d.architectedBy,
		scope:         d.scope,
		notLookedAt:   d.notLookedAt,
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
