package projectregistry_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/create"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/infrastructure/projectregistry"
)

var (
	_ loaddeclaration.ProjectRules     = (*projectregistry.Registry)(nil)
	_ registerdeclared.ProjectRegistry = (*projectregistry.Registry)(nil)
)

func intp(value int) *int { return &value }

func floatp(value float64) *float64 { return &value }

func declare(t *testing.T, name, pattern, branch string, languages []string, gate ...declaredproject.GateRule) declaredproject.Project {
	t.Helper()
	scope, err := valueobjects.NewScope(projecttest.TargetPattern(t, pattern), nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	var opts []declaredproject.Option
	if branch != "" {
		opts = append(opts, declaredproject.FollowingBranch(branch))
	}
	project, err := declaredproject.New(name, projecttest.TargetPattern(t, pattern), languages, gate, plan, opts...)
	require.NoError(t, err)
	return project
}

func newRegistry() (*projectregistry.Registry, *projectmemory.ProjectRepository) {
	repository := projectmemory.NewProjectRepository()
	return projectregistry.New(create.NewHandler(repository)), repository
}

func stored(t *testing.T, repository *projectmemory.ProjectRepository, id string) projectagg.Project {
	t.Helper()
	projectID, err := valueobjects.ParseProjectID(id)
	require.NoError(t, err)
	project, err := repository.FindByID(context.Background(), tenant.LocalTenantID, projectID)
	require.NoError(t, err)
	return project
}

func TestNewPanicsOnNilHandler(t *testing.T) {
	assert.Panics(t, func() { projectregistry.New(nil) })
}

func TestRegisterBornsTheProjectThroughTheProjectContext(t *testing.T) {
	registry, repository := newRegistry()
	minDelta := 1.5
	project := declare(t, "Web App", "//web/...", "develop", []string{"Go", "typescript"},
		declaredproject.FindingsRule(intp(0), nil, nil, nil),
		declaredproject.CoverageRule(floatp(80), &minDelta),
	)

	registered, err := registry.Register(context.Background(), tenant.LocalTenantID, project)

	require.NoError(t, err)
	assert.Equal(t, "web-app", registered.Key)
	born := stored(t, repository, registered.ID)
	assert.Equal(t, "web-app", born.Key().String())
	assert.Equal(t, "Web App", born.Name().String())
	assert.Equal(t, "//web/...", born.Pattern().String())
	assert.Equal(t, "develop", born.DefaultBranch().String())
	require.Len(t, born.Languages(), 2)
	assert.Equal(t, "go", born.Languages()[0].String())
	require.Len(t, born.GatePolicy().Rules(), 2)
	assert.Equal(t, "code_quality", born.GatePolicy().Rules()[0].Subtype())
	assert.Equal(t, "coverage", born.GatePolicy().Rules()[1].Subtype())
}

func TestRegisterWithoutDefaultBranchKeepsWhatTheProjectContextDecides(t *testing.T) {
	registry, repository := newRegistry()

	registered, err := registry.Register(context.Background(), tenant.LocalTenantID, declare(t, "core", "//core/...", "", nil))

	require.NoError(t, err)
	assert.Equal(t, "main", stored(t, repository, registered.ID).DefaultBranch().String())
}

func TestRegisterAndPreviewRefuseABlankDeclaredBranch(t *testing.T) {
	registry, _ := newRegistry()
	scope, err := valueobjects.NewScope(projecttest.TargetPattern(t, "//core/..."), nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	project, err := declaredproject.New("core", projecttest.TargetPattern(t, "//core/..."), nil, nil, plan, declaredproject.FollowingBranch("  "))
	require.NoError(t, err)

	_, previewErr := registry.Preview(tenant.LocalTenantID, project)
	_, registerErr := registry.Register(context.Background(), tenant.LocalTenantID, project)

	require.Error(t, previewErr)
	require.Error(t, registerErr)
}

func TestRegisterRefusesAKeyThatAnotherProjectAlreadyHas(t *testing.T) {
	registry, _ := newRegistry()
	_, err := registry.Register(context.Background(), tenant.LocalTenantID, declare(t, "Web App", "//web/...", "", nil))
	require.NoError(t, err)

	_, err = registry.Register(context.Background(), tenant.LocalTenantID, declare(t, "web-app", "//other/...", "", nil))

	require.Error(t, err)
	assert.ErrorIs(t, err, projectagg.ErrDuplicateProjectKey)
}

func TestRegisterRefusesWhatTheProjectContextRefuses(t *testing.T) {
	registry, _ := newRegistry()

	_, err := registry.Register(context.Background(), tenant.LocalTenantID, declare(t, "core", "//core/...", "bad..name", nil))

	require.Error(t, err)
}

func TestPreviewTranslatesEveryKindOfRuleToWhatTheProjectWouldHold(t *testing.T) {
	minDelta := -1.5
	registry, _ := newRegistry()
	project := declare(t, "core", "//core/...", "", []string{"go"},
		declaredproject.FindingsRule(intp(1), intp(2), nil, intp(3)),
		declaredproject.CoverageRule(floatp(80), &minDelta),
		declaredproject.NewCodeCoverageRule(floatp(70)),
		declaredproject.ViolationsRule(intp(4), intp(1)),
		declaredproject.LicenseRule([]string{"GPL-3.0"}),
	)

	draft, err := registry.Preview(tenant.LocalTenantID, project)

	require.NoError(t, err)
	require.Len(t, draft.GateRules, 5)
	assert.Equal(t, loaddeclaration.GateRuleView{
		Subtype: "code_quality", Rule: "findings", Strategy: "count_by_severity",
		Thresholds:  map[string]float64{"maxError": 1, "maxWarning": 2, "maxNote": 0},
		Written:     map[string]float64{"max_error": 1, "max_warning": 2},
		MinResolved: intp(3),
	}, draft.GateRules[0])
	assert.Equal(t, loaddeclaration.GateRuleView{
		Subtype: "coverage", Rule: "coverage", Strategy: "min_percentage",
		Thresholds: map[string]float64{"min": 80}, Written: map[string]float64{"min": 80}, MinDelta: &minDelta,
	}, draft.GateRules[1])
	assert.Equal(t, "new_code_coverage", draft.GateRules[2].Subtype)
	assert.Equal(t, "min_new_code_coverage", draft.GateRules[2].Strategy)
	assert.Equal(t, map[string]float64{"min": 70}, draft.GateRules[2].Thresholds)
	assert.Equal(t, "architecture", draft.GateRules[3].Subtype)
	assert.Equal(t, "architecture_violations", draft.GateRules[3].Rule)
	assert.Equal(t, "max_violations", draft.GateRules[3].Strategy)
	assert.Equal(t, map[string]float64{"max": 4}, draft.GateRules[3].Thresholds)
	assert.Equal(t, intp(1), draft.GateRules[3].MinResolved)
	assert.Equal(t, "license", draft.GateRules[4].Subtype)
	assert.Equal(t, "forbidden_list", draft.GateRules[4].Strategy)
	assert.Equal(t, []string{"GPL-3.0"}, draft.GateRules[4].Forbidden)
}

func TestPreviewOfFindingsWithoutThresholdsIsZeroTolerance(t *testing.T) {
	registry, _ := newRegistry()
	project := declare(t, "core", "//core/...", "", nil, declaredproject.FindingsRule(nil, nil, nil, nil))

	draft, err := registry.Preview(tenant.LocalTenantID, project)

	require.NoError(t, err)
	require.Len(t, draft.GateRules, 1)
	assert.Equal(t, "code_quality", draft.GateRules[0].Subtype)
	assert.Equal(t, "zero_tolerance", draft.GateRules[0].Strategy)
	assert.Empty(t, draft.GateRules[0].Thresholds)
}

func TestPreviewDescribesKeyBranchAndLanguages(t *testing.T) {
	registry, _ := newRegistry()

	draft, err := registry.Preview(tenant.LocalTenantID, declare(t, "Web App", "//web/...", "", []string{"Go", "go", "Java"}))

	require.NoError(t, err)
	assert.Equal(t, "web-app", draft.Key)
	assert.Equal(t, "main", draft.DefaultBranch)
	assert.Equal(t, []string{"go", "java"}, draft.Languages)
	assert.Nil(t, draft.GateRules)
}

func TestPreviewWithoutLanguagesDescribesAnEmptyList(t *testing.T) {
	registry, _ := newRegistry()

	draft, err := registry.Preview(tenant.LocalTenantID, declare(t, "core", "//core/...", "", nil))

	require.NoError(t, err)
	assert.NotNil(t, draft.Languages)
	assert.Empty(t, draft.Languages)
}

func TestPreviewDoesNotSaveAnything(t *testing.T) {
	registry, repository := newRegistry()

	_, err := registry.Preview(tenant.LocalTenantID, declare(t, "core", "//core/...", "", nil))
	require.NoError(t, err)

	registered, err := registry.Register(context.Background(), tenant.LocalTenantID, declare(t, "core", "//core/...", "", nil))
	require.NoError(t, err)
	assert.Equal(t, "core", stored(t, repository, registered.ID).Key().String())
}

func TestPreviewRefusesWhatTheProjectContextRefuses(t *testing.T) {
	tests := []struct {
		name    string
		project func(t *testing.T) declaredproject.Project
	}{
		{name: "name without a key", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "!!!", "//core/...", "", nil)
		}},
		{name: "blank name", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "   ", "//core/...", "", nil)
		}},
		{name: "branch", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "bad branch", nil)
		}},
		{name: "blank language", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", []string{"go", "  "})
		}},
		{name: "negative threshold", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.FindingsRule(intp(-3), nil, nil, nil))
		}},
		{name: "coverage above one hundred", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.CoverageRule(floatp(150), nil))
		}},
		{name: "license without forbidden", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.LicenseRule(nil))
		}},
		{name: "negative violations", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.ViolationsRule(intp(-1), nil))
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			registry, _ := newRegistry()

			_, err := registry.Preview(tenant.LocalTenantID, testCase.project(t))

			require.Error(t, err)
		})
	}
}

func TestRefusalsSpeakTheWordsOfTheFile(t *testing.T) {
	long := strings.Repeat("a", 65)
	tests := []struct {
		name    string
		project func(t *testing.T) declaredproject.Project
		want    string
	}{
		{name: "blank name", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "   ", "//core/...", "", nil)
		}, want: "name: must not be empty"},
		{name: "name without a key", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "!!!", "//core/...", "", nil)
		}, want: "name: needs at least one letter from a to z or a digit"},
		{name: "name in another alphabet", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "Сервис", "//core/...", "", nil)
		}, want: "name: needs at least one letter from a to z or a digit"},
		{name: "name too long", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, long, "//core/...", "", nil)
		}, want: "name: invalid project: key must be 1-64 characters"},
		{name: "language", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", []string{"go", "  "})
		}, want: "tooling: invalid language: must not be empty"},
		{name: "findings", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.FindingsRule(intp(-3), nil, nil, nil))
		}, want: `findings: invalid gate policy rule: threshold "max_error" must be a whole number between 0 and 2147483647`},
		{name: "coverage", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.CoverageRule(floatp(150), nil))
		}, want: `coverage: invalid gate policy rule: threshold "min" must be between 0 and 100`},
		{name: "new code coverage", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.NewCodeCoverageRule(floatp(-1)))
		}, want: `new_code_coverage: invalid gate policy rule: threshold "min" must be between 0 and 100`},
		{name: "violations", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.ViolationsRule(intp(-1), nil))
		}, want: `architecture_violations: invalid gate policy rule: threshold "max" must be a whole number between 0 and 2147483647`},
		{name: "license", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.LicenseRule(nil))
		}, want: "license: invalid gate policy rule: forbidden list must not be empty"},
		{name: "coverage without a minimum", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.CoverageRule(nil, nil))
		}, want: `coverage: invalid gate policy rule: threshold "min" is required`},
		{name: "new code coverage without a minimum", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.NewCodeCoverageRule(nil))
		}, want: `new_code_coverage: invalid gate policy rule: threshold "min" is required`},
		{name: "violations without a maximum", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil, declaredproject.ViolationsRule(nil, intp(1)))
		}, want: `architecture_violations: invalid gate policy rule: threshold "max" is required`},
		{name: "the rule that is wrong among others", project: func(t *testing.T) declaredproject.Project {
			t.Helper()
			return declare(t, "core", "//core/...", "", nil,
				declaredproject.FindingsRule(nil, nil, nil, nil),
				declaredproject.CoverageRule(floatp(80), nil),
				declaredproject.LicenseRule(nil),
			)
		}, want: "license: invalid gate policy rule: forbidden list must not be empty"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			registry, _ := newRegistry()
			project := testCase.project(t)

			_, previewErr := registry.Preview(tenant.LocalTenantID, project)
			_, registerErr := registry.Register(context.Background(), tenant.LocalTenantID, project)

			require.Error(t, previewErr)
			assert.Equal(t, testCase.want, previewErr.Error())
			require.Error(t, registerErr)
			assert.Equal(t, testCase.want, registerErr.Error())
			assert.Equal(t, failure.Validation, failure.Of(previewErr))
		})
	}
}

func TestARefusedBranchIsAFaultOfTheFileNotOfTheProject(t *testing.T) {
	tests := []struct {
		name   string
		branch string
		want   string
	}{
		{name: "blank", branch: "  ", want: "default_branch: must not be empty"},
		{name: "not a branch name", branch: "bad branch", want: `default_branch: invalid project: "bad branch" is not a valid branch name`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			registry, _ := newRegistry()
			project := declare(t, "core", "//core/...", testCase.branch, nil)

			_, previewErr := registry.Preview(tenant.LocalTenantID, project)
			_, registerErr := registry.Register(context.Background(), tenant.LocalTenantID, project)

			for _, err := range []error{previewErr, registerErr} {
				var fault *loaddeclaration.FileError
				require.ErrorAs(t, err, &fault)
				assert.Equal(t, "default_branch", fault.Section())
				assert.Equal(t, testCase.want, err.Error())
				assert.Equal(t, failure.Validation, failure.Of(err))
			}
		})
	}
}
