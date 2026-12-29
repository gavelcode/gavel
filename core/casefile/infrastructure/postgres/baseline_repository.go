package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ casefilerepo.BaselineRepository = (*BaselineRepository)(nil)

type BaselineRepository struct {
	db *database.DB
}

func NewBaselineRepository(db *database.DB) *BaselineRepository {
	return &BaselineRepository{db: db}
}

type fileCoverageDTO struct {
	FilePath  string `json:"file_path"`
	Covered   []int  `json:"covered"`
	Uncovered []int  `json:"uncovered,omitempty"`
}

func (r *BaselineRepository) Save(ctx context.Context, toSave baseline.Baseline) error {
	fingerprints, err := findingsColumn(toSave.Standing().Findings())
	if err != nil {
		return fmt.Errorf("marshal fingerprints: %w", err)
	}
	violations, err := violationsColumn(toSave.Standing().Violations())
	if err != nil {
		return fmt.Errorf("marshal arch ids: %w", err)
	}
	percent, byFile, coverageScope, err := coverageColumns(toSave.Standing().Coverage())
	if err != nil {
		return err
	}
	findingOrigins, err := originsColumn(toSave.Standing().Findings().Origins())
	if err != nil {
		return fmt.Errorf("marshal finding origins: %w", err)
	}
	violationOrigins, err := originsColumn(toSave.Standing().Violations().Origins())
	if err != nil {
		return fmt.Errorf("marshal violation origins: %w", err)
	}

	var result sql.Result
	if toSave.Version() == 0 {
		result, err = r.db.ExecContext(ctx, `
			INSERT INTO project_baselines (project_id, branch, tenant_id, fingerprints, arch_ids, coverage_percent, coverage_by_file, coverage_scope, stands_for_run_started_at, stands_for_started_at, finding_origins, violation_origins, version)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT (project_id, branch) DO NOTHING
		`, toSave.ProjectID().UUID(), toSave.Branch().String(), toSave.TenantID().UUID(),
			fingerprints, violations, percent, byFile, coverageScope, standsForColumn(toSave.StandsFor()), standsForColumn(toSave.StandsForRunStartedAt()), findingOrigins, violationOrigins)
	} else {
		result, err = r.db.ExecContext(ctx, `
			UPDATE project_baselines
			SET fingerprints = ?, arch_ids = ?, coverage_percent = ?, coverage_by_file = ?, coverage_scope = ?, stands_for_run_started_at = ?, stands_for_started_at = ?, finding_origins = ?, violation_origins = ?, version = version + 1
			WHERE project_id = ? AND branch = ? AND tenant_id = ? AND version = ?
		`, fingerprints, violations, percent, byFile, coverageScope, standsForColumn(toSave.StandsFor()), standsForColumn(toSave.StandsForRunStartedAt()), findingOrigins, violationOrigins,
			toSave.ProjectID().UUID(), toSave.Branch().String(), toSave.TenantID().UUID(), toSave.Version())
	}
	if err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s on %s at version %d", baseline.ErrConcurrentUpdate, toSave.ProjectID(), toSave.Branch(), toSave.Version())
	}
	return nil
}

type storedBaseline struct {
	fingerprints     string
	violations       string
	percent          *float64
	byFile           *string
	coverageScope    *string
	standsForRun     sql.NullTime
	startedAt        sql.NullTime
	findingOrigins   string
	violationOrigins string
	version          int
}

func (r *BaselineRepository) FindByBranch(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) (baseline.Baseline, error) {
	var stored storedBaseline
	err := r.db.QueryRowContext(ctx, `
		SELECT fingerprints, arch_ids, coverage_percent, coverage_by_file, coverage_scope, stands_for_run_started_at, stands_for_started_at, finding_origins, violation_origins, version
		FROM project_baselines
		WHERE project_id = ? AND branch = ? AND tenant_id = ?
	`, projectID.UUID(), branch.String(), tenantID.UUID()).Scan(&stored.fingerprints, &stored.violations, &stored.percent, &stored.byFile, &stored.coverageScope,
		&stored.standsForRun, &stored.startedAt, &stored.findingOrigins, &stored.violationOrigins, &stored.version)
	if errors.Is(err, sql.ErrNoRows) {
		return baseline.Baseline{}, fmt.Errorf("%w: %s on %s", baseline.ErrBaselineNotFound, projectID, branch)
	}
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("query baseline: %w", err)
	}
	known, err := stored.standing()
	if err != nil {
		return baseline.Baseline{}, database.Unreadable("baseline of project "+projectID.String()+" on "+branch.String(), err)
	}
	rebuilt, err := baseline.Reconstitute(tenantID, projectID, branch, known, stored.standsForRun.Time.UTC(), stored.version)
	if err != nil {
		return baseline.Baseline{}, database.Unreadable("baseline of project "+projectID.String()+" on "+branch.String(), err)
	}
	return rebuilt.ForRunStartedAt(stored.startedAt.Time.UTC()), nil
}

func (stored storedBaseline) standing() (standing.Standing, error) {
	findings, err := findingsFrom(stored.fingerprints)
	if err != nil {
		return standing.Standing{}, err
	}
	violations, err := violationsFrom(stored.violations)
	if err != nil {
		return standing.Standing{}, err
	}
	findingOrigins, err := originsFrom(stored.findingOrigins)
	if err != nil {
		return standing.Standing{}, fmt.Errorf("finding origins: %w", err)
	}
	violationOrigins, err := originsFrom(stored.violationOrigins)
	if err != nil {
		return standing.Standing{}, fmt.Errorf("violation origins: %w", err)
	}
	coverage, err := coverageFrom(stored.percent, stored.byFile, stored.coverageScope)
	if err != nil {
		return standing.Standing{}, fmt.Errorf("coverage: %w", err)
	}
	return standing.New(findings.WithOrigins(findingOrigins), violations.WithOrigins(violationOrigins), coverage), nil
}

func standsForColumn(standsFor time.Time) any {
	if standsFor.IsZero() {
		return nil
	}
	return standsFor
}

func findingsColumn(findings standing.Findings) (string, error) {
	filed := make(map[string][]string)
	for subtype, fingerprints := range findings.BySubtype() {
		if fingerprints == nil {
			fingerprints = []string{}
		}
		filed[subtype.String()] = fingerprints
	}
	encoded, err := json.Marshal(filed)
	if err != nil {
		return "", fmt.Errorf("marshal fingerprints: %w", err)
	}
	return string(encoded), nil
}

func findingsFrom(column string) (standing.Findings, error) {
	var filed map[string][]string
	if err := json.Unmarshal([]byte(column), &filed); err != nil {
		return standing.Findings{}, fmt.Errorf("unmarshal fingerprints: %w", err)
	}
	bySubtype := make(map[evidence.Subtype][]string, len(filed))
	for name, fingerprints := range filed {
		subtype, err := evidence.NewSubtype(name)
		if err != nil {
			return standing.Findings{}, fmt.Errorf("read the subtype of the fingerprints of a baseline: %w", err)
		}
		bySubtype[subtype] = fingerprints
	}
	known, err := standing.KnownFindings(bySubtype)
	if err != nil {
		return standing.Findings{}, fmt.Errorf("file the fingerprints of a baseline: %w", err)
	}
	return known, nil
}

func violationsColumn(violations standing.Violations) (string, error) {
	if !violations.IsKnown() {
		return "null", nil
	}
	ids := violations.IDs()
	if ids == nil {
		ids = []string{}
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return "", fmt.Errorf("marshal arch ids: %w", err)
	}
	return string(encoded), nil
}

func violationsFrom(column string) (standing.Violations, error) {
	var ids []string
	if err := json.Unmarshal([]byte(column), &ids); err != nil {
		return standing.Violations{}, fmt.Errorf("unmarshal arch ids: %w", err)
	}
	if ids == nil {
		return standing.UnknownViolations(), nil
	}
	return standing.KnownViolations(ids), nil
}

type scopeDTO struct {
	Pattern  string   `json:"pattern"`
	Excludes []string `json:"excludes,omitempty"`
}

func coverageColumns(coverage standing.Coverage) (*float64, *string, *string, error) {
	percent, measured := coverage.Percent()
	if !measured {
		return nil, nil, nil, nil
	}
	scope, err := scopeColumn(coverage)
	if err != nil {
		return nil, nil, nil, err
	}
	files := coverage.Files()
	if len(files) == 0 {
		return &percent, nil, scope, nil
	}
	dtos := make([]fileCoverageDTO, 0, len(files))
	for _, file := range files {
		dtos = append(dtos, fileCoverageDTO{FilePath: file.Path(), Covered: file.Covered(), Uncovered: file.Uncovered()})
	}
	encoded, err := json.Marshal(dtos)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("marshal file coverage: %w", err)
	}
	byFile := string(encoded)
	return &percent, &byFile, scope, nil
}

func scopeColumn(coverage standing.Coverage) (*string, error) {
	scope, known := coverage.Scope()
	if !known {
		return nil, nil
	}
	dto := scopeDTO{Pattern: scope.Pattern().String()}
	for _, exclude := range scope.Excludes() {
		dto.Excludes = append(dto.Excludes, exclude.String())
	}
	encoded, err := json.Marshal(dto)
	if err != nil {
		return nil, fmt.Errorf("marshal the scope of the coverage: %w", err)
	}
	column := string(encoded)
	return &column, nil
}

func coverageScopeFrom(column string) (projectvo.Scope, error) {
	var dto scopeDTO
	if err := json.Unmarshal([]byte(column), &dto); err != nil {
		return projectvo.Scope{}, fmt.Errorf("unmarshal the scope of the coverage: %w", err)
	}
	pattern, err := projectvo.NewTargetPattern(dto.Pattern)
	if err != nil {
		return projectvo.Scope{}, fmt.Errorf("pattern of the scope: %w", err)
	}
	excludes := make([]projectvo.TargetPattern, 0, len(dto.Excludes))
	for _, each := range dto.Excludes {
		exclude, err := projectvo.NewTargetPattern(each)
		if err != nil {
			return projectvo.Scope{}, fmt.Errorf("exclude of the scope: %w", err)
		}
		excludes = append(excludes, exclude)
	}
	scope, err := projectvo.NewScope(pattern, excludes)
	if err != nil {
		return projectvo.Scope{}, fmt.Errorf("scope of the coverage: %w", err)
	}
	return scope, nil
}

func coverageFrom(percent *float64, byFileJSON, scopeJSON *string) (standing.Coverage, error) {
	if percent == nil {
		return standing.Unmeasured(), nil
	}
	var files []standing.FileCoverage
	if byFileJSON != nil {
		var dtos []fileCoverageDTO
		if err := json.Unmarshal([]byte(*byFileJSON), &dtos); err != nil {
			return standing.Coverage{}, fmt.Errorf("unmarshal file coverage: %w", err)
		}
		for _, dto := range dtos {
			file, err := standing.NewFileCoverage(dto.FilePath, dto.Covered, dto.Uncovered)
			if err != nil {
				return standing.Coverage{}, fmt.Errorf("file coverage: %w", err)
			}
			files = append(files, file)
		}
	}
	coverage, err := standing.NewCoverage(*percent, files)
	if err != nil {
		return standing.Coverage{}, fmt.Errorf("coverage: %w", err)
	}
	if scopeJSON != nil {
		scope, err := coverageScopeFrom(*scopeJSON)
		if err != nil {
			return standing.Coverage{}, err
		}
		coverage = coverage.MeasuredOver(scope)
	}
	return coverage, nil
}

type originDTO struct {
	Source string `json:"source,omitempty"`
	File   string `json:"file,omitempty"`
}

func originsColumn(origins map[string]standing.Origin) (string, error) {
	filed := make(map[string]originDTO, len(origins))
	for key, origin := range origins {
		source, _ := origin.Source()
		place, _ := origin.Place()
		filed[key] = originDTO{Source: source.String(), File: place}
	}
	encoded, err := json.Marshal(filed)
	if err != nil {
		return "", fmt.Errorf("marshal origins: %w", err)
	}
	return string(encoded), nil
}

func originsFrom(column string) (map[string]standing.Origin, error) {
	var filed map[string]originDTO
	if err := json.Unmarshal([]byte(column), &filed); err != nil {
		return nil, fmt.Errorf("unmarshal origins: %w", err)
	}
	origins := make(map[string]standing.Origin, len(filed))
	for key, dto := range filed {
		if dto.Source == "" {
			origins[key] = standing.NewOrigin(evidence.Source{}, dto.File)
			continue
		}
		named, err := evidence.NewSource(dto.Source)
		if err != nil {
			return nil, fmt.Errorf("origin of %s: %w", key, err)
		}
		origins[key] = standing.NewOrigin(named, dto.File)
	}
	return origins, nil
}
