package create_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func fieldErrorOf(t *testing.T, err error) *create.FieldError {
	t.Helper()
	var wrong *create.FieldError
	require.ErrorAs(t, err, &wrong)
	return wrong
}

func TestNewCommandSaysWhichFieldIsBlank(t *testing.T) {
	tests := []struct {
		name    string
		tenant  string
		key     string
		project string
		options []create.Option
		field   create.Field
	}{
		{name: "tenant", tenant: " ", key: "svc", project: "svc", field: create.FieldTenantID},
		{name: "key", tenant: testTenant.String(), key: " ", project: "svc", field: create.FieldKey},
		{name: "name", tenant: testTenant.String(), key: "svc", project: " ", field: create.FieldName},
		{name: "pattern", tenant: testTenant.String(), key: "svc", project: "svc", options: []create.Option{create.WithTargetPattern(" ")}, field: create.FieldTargetPattern},
		{name: "branch", tenant: testTenant.String(), key: "svc", project: "svc", options: []create.Option{create.WithDefaultBranch(" ")}, field: create.FieldDefaultBranch},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := create.NewCommand(testCase.tenant, testCase.key, testCase.project, testCase.options...)

			wrong := fieldErrorOf(t, err)
			assert.Equal(t, testCase.field, wrong.Field())
			assert.Equal(t, -1, wrong.Index())
			require.ErrorIs(t, wrong.Cause(), create.ErrBlank)
			require.ErrorIs(t, err, create.ErrInvalidCommand)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewCommandSaysWhichLanguageIsWrong(t *testing.T) {
	_, err := create.NewCommand(testTenant.String(), "backend", "Backend", create.WithLanguages([]string{"go", "  "}))

	wrong := fieldErrorOf(t, err)
	assert.Equal(t, create.FieldLanguages, wrong.Field())
	assert.Equal(t, 1, wrong.Index())
	require.Error(t, wrong.Cause())
	assert.Equal(t, "invalid language: must not be empty", wrong.Cause().Error())
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewCommandSaysWhichGateRuleIsWrong(t *testing.T) {
	gate := gateinput.Input{Rules: []gateinput.RuleInput{
		{Subtype: "code_quality", Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance}},
		{Subtype: "coverage", Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: projecttest.Number(101)}}},
	}}

	_, err := create.NewCommand(testTenant.String(), "backend", "Backend", create.WithGate(gate))

	wrong := fieldErrorOf(t, err)
	assert.Equal(t, create.FieldGate, wrong.Field())
	assert.Equal(t, 1, wrong.Index())
	require.ErrorIs(t, wrong.Cause(), gatepolicy.ErrInvalidRule)
	assert.Equal(t, `invalid gate policy rule: threshold "min" must be between 0 and 100`, wrong.Cause().Error())
	require.ErrorIs(t, err, create.ErrInvalidCommand)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestPreviewSaysWhichFieldTheProjectRefuses(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		options []create.Option
		field   create.Field
		cause   error
	}{
		{name: "key", key: "UPPER_CASE", field: create.FieldKey, cause: valueobjects.ErrInvalidProject},
		{name: "branch", key: "backend", options: []create.Option{create.WithDefaultBranch("bad..name")}, field: create.FieldDefaultBranch, cause: valueobjects.ErrInvalidProject},
		{name: "pattern", key: "backend", options: []create.Option{create.WithTargetPattern("backend")}, field: create.FieldTargetPattern, cause: valueobjects.ErrInvalidProject},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cmd, err := create.NewCommand(testTenant.String(), testCase.key, "Backend", testCase.options...)
			require.NoError(t, err)

			_, previewErr := create.Preview(cmd)
			_, executeErr := create.NewHandler(newFakeProjectRepo()).Execute(context.Background(), cmd)

			for _, got := range []error{previewErr, executeErr} {
				wrong := fieldErrorOf(t, got)
				assert.Equal(t, testCase.field, wrong.Field())
				assert.Equal(t, -1, wrong.Index())
				require.ErrorIs(t, wrong.Cause(), testCase.cause)
				assert.Equal(t, failure.Validation, failure.Of(got))
			}
		})
	}
}

func TestNewCommandSaysTheTenantIsNotAUuid(t *testing.T) {
	_, err := create.NewCommand("not-a-uuid", "svc", "svc")

	wrong := fieldErrorOf(t, err)
	assert.Equal(t, create.FieldTenantID, wrong.Field())
	require.ErrorIs(t, wrong.Cause(), tenant.ErrInvalidTenant)
	require.ErrorIs(t, err, create.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestABlankFieldIsCalledAsInTheContract(t *testing.T) {
	for want, option := range map[string]create.Option{
		"target_pattern must": create.WithTargetPattern(" "),
		"default_branch must": create.WithDefaultBranch(" "),
	} {
		_, err := create.NewCommand(testTenant.String(), "svc", "svc", option)

		assert.ErrorContains(t, err, want)
	}
}
