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
	percent, byFile, err := coverageColumns(toSave.Standing().Coverage())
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
			INSERT INTO project_baselines (project_id, branch, tenant_id, fingerprints, arch_ids, coverage_percent, coverage_by_file, stands_for_run_started_at, finding_origins, violation_origins, version)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT (project_id, branch) DO NOTHING
		`, toSave.ProjectID().UUID(), toSave.Branch().String(), toSave.TenantID().UUID(),
			fingerprints, violations, percent, byFile, standsForColumn(toSave.StandsFor()), findingOrigins, violationOrigins)
	} else {
		result, err = r.db.ExecContext(ctx, `
			UPDATE project_baselines
			SET fingerprints = ?, arch_ids = ?, coverage_percent = ?, coverage_by_file = ?, stands_for_run_started_at = ?, finding_origins = ?, violation_origins = ?, version = version + 1
			WHERE project_id = ? AND branch = ? AND tenant_id = ? AND version = ?
		`, fingerprints, violations, percent, byFile, standsForColumn(toSave.StandsFor()), findingOrigins, violationOrigins,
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

func (r *BaselineRepository) FindByBranch(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) (baseline.Baseline, error) {
	var fingerprintsJSON, violationsJSON, findingOriginsJSON, violationOriginsJSON string
	var percent *float64
	var byFileJSON *string
	var standsForRun sql.NullTime
	var version int
	err := r.db.QueryRowContext(ctx, `
		SELECT fingerprints, arch_ids, coverage_percent, coverage_by_file, stands_for_run_started_at, finding_origins, violation_origins, version
		FROM project_baselines
		WHERE project_id = ? AND branch = ? AND tenant_id = ?
	`, projectID.UUID(), branch.String(), tenantID.UUID()).Scan(&fingerprintsJSON, &violationsJSON, &percent, &byFileJSON, &standsForRun, &findingOriginsJSON, &violationOriginsJSON, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return baseline.Baseline{}, fmt.Errorf("%w: %s on %s", baseline.ErrBaselineNotFound, projectID, branch)
	}
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("query baseline: %w", err)
	}

	rebuilt, err := rebuildBaseline(tenantID, projectID, branch, fingerprintsJSON, violationsJSON, findingOriginsJSON, violationOriginsJSON, percent, byFileJSON, standsForRun.Time, version)
	if err != nil {
		return baseline.Baseline{}, database.Unreadable("baseline of project "+projectID.String()+" on "+branch.String(), err)
	}
	return rebuilt, nil
}

func rebuildBaseline(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, fingerprintsJSON, violationsJSON, findingOriginsJSON, violationOriginsJSON string, percent *float64, byFileJSON *string, standsForRun time.Time, version int) (baseline.Baseline, error) {
	findings, err := findingsFrom(fingerprintsJSON)
	if err != nil {
		return baseline.Baseline{}, err
	}
	violations, err := violationsFrom(violationsJSON)
	if err != nil {
		return baseline.Baseline{}, err
	}
	findingOrigins, err := originsFrom(findingOriginsJSON)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("finding origins: %w", err)
	}
	violationOrigins, err := originsFrom(violationOriginsJSON)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("violation origins: %w", err)
	}
	findings = findings.WithOrigins(findingOrigins)
	violations = violations.WithOrigins(violationOrigins)
	coverage, err := coverageFrom(percent, byFileJSON)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("coverage: %w", err)
	}
	stored, err := baseline.Reconstitute(tenantID, projectID, branch, standing.New(findings, violations, coverage), standsForRun.UTC(), version)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("reconstitute baseline: %w", err)
	}
	return stored, nil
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

func coverageColumns(coverage standing.Coverage) (*float64, *string, error) {
	percent, measured := coverage.Percent()
	if !measured {
		return nil, nil, nil
	}
	files := coverage.Files()
	if len(files) == 0 {
		return &percent, nil, nil
	}
	dtos := make([]fileCoverageDTO, 0, len(files))
	for _, file := range files {
		dtos = append(dtos, fileCoverageDTO{FilePath: file.Path(), Covered: file.Covered(), Uncovered: file.Uncovered()})
	}
	encoded, err := json.Marshal(dtos)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal file coverage: %w", err)
	}
	byFile := string(encoded)
	return &percent, &byFile, nil
}

func coverageFrom(percent *float64, byFileJSON *string) (standing.Coverage, error) {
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
