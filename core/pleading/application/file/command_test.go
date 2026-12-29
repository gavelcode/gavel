package file_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/pleading/application/file"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

var (
	tenantText  = uuid.NewString()
	projectText = uuid.NewString()
)

func newCommand(t *testing.T) file.Command {
	t.Helper()
	cmd, err := file.NewCommand(tenantText, projectText, 42, "Add login", "alice", "feature", "main", "abc123", "feature")
	require.NoError(t, err)
	return cmd
}

func TestNewCommandKeepsTypedValues(t *testing.T) {
	cmd := newCommand(t)

	assert.Equal(t, tenantText, cmd.TenantID().String())
	assert.Equal(t, projectText, cmd.ProjectID().String())
	assert.Equal(t, 42, cmd.Number().Int())
	assert.Equal(t, "Add login", cmd.Proposal().Title().String())
	assert.Equal(t, "alice", cmd.Proposal().Petitioner().String())
	assert.Equal(t, "feature", cmd.Proposal().Source().String())
	assert.Equal(t, "main", cmd.Proposal().Target().String())
	assert.Equal(t, "abc123", cmd.Commit().String())
	assert.Equal(t, "feature", cmd.RunBranch().String())
}

func TestNewCommandRefusesAnIdThatIsNotAUUIDAndSaysWhich(t *testing.T) {
	_, err := file.NewCommand("nope", projectText, 1, "t", "", "s", "d", "x", "s")
	require.ErrorIs(t, err, file.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")
	assert.Equal(t, failure.Validation, failure.Of(err))

	_, err = file.NewCommand(tenantText, "nope", 1, "t", "", "s", "d", "x", "s")
	require.ErrorIs(t, err, file.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "project id")

	_, err = file.NewCommand("", projectText, 1, "t", "", "s", "d", "x", "s")
	require.ErrorIs(t, err, file.ErrInvalidCommand)
	_, err = file.NewCommand(tenantText, " ", 1, "t", "", "s", "d", "x", "s")
	require.ErrorIs(t, err, file.ErrInvalidCommand)
}

func TestNewCommandSaysWhatWasBeingDoneAndThenWhatIsWrongOnce(t *testing.T) {
	tests := []struct {
		name string
		args []any
		want string
	}{
		{"number", []any{0, "t", "", "s", "d", "x", "s"}, "invalid pleading: number must be from 1 to 2147483647, got 0"},
		{"title", []any{1, " ", "", "s", "d", "x", "s"}, "invalid pleading: title must not be empty"},
		{"long title", []any{1, strings.Repeat("a", pleadingvo.MaxTitleLength+1), "", "s", "d", "x", "s"}, "invalid pleading: title has more than 500 characters"},
		{"petitioner", []any{1, "t", "a\nb", "s", "d", "x", "s"}, "invalid pleading: petitioner has a control character (U+000A)"},
		{"commit", []any{1, "t", "", "s", "d", "", "s"}, "invalid pleading: commit must not be empty"},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := file.NewCommand(tenantText, projectText, tcase.args[0].(int), tcase.args[1].(string), tcase.args[2].(string), tcase.args[3].(string), tcase.args[4].(string), tcase.args[5].(string), tcase.args[6].(string))

			require.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
			assert.Equal(t, "file pull request: "+tcase.want, err.Error())
		})
	}
}

func TestNewCommandAcceptsARunRecordedUnderHEADBecauseItIsOnlyTheNameItWasRecordedUnder(t *testing.T) {
	cmd, err := file.NewCommand(tenantText, projectText, 1, "t", "", "feature", "main", "x", "HEAD")

	require.NoError(t, err)
	assert.Equal(t, "HEAD", cmd.RunBranch().String())
}

func TestNewCommandRefusesABranchThatIsNotOneAndSaysWhich(t *testing.T) {
	for _, field := range []string{"source branch", "target branch"} {
		args := map[string]string{"source branch": "feature", "target branch": "main", "run branch": "feature"}
		args[field] = "HEAD"
		_, err := file.NewCommand(tenantText, projectText, 1, "t", "", args["source branch"], args["target branch"], "x", args["run branch"])

		require.Error(t, err, field)
		assert.Equal(t, failure.Validation, failure.Of(err), field)
		assert.Contains(t, err.Error(), fmt.Sprintf("%s: ", field))
		assert.Contains(t, err.Error(), `"HEAD" is not a valid branch name`)
		assert.NotContains(t, err.Error(), "invalid project")
		assert.Equal(t, fmt.Sprintf(`%s: "HEAD" is not a valid branch name`, field), err.Error())
	}

	_, err := file.NewCommand(tenantText, projectText, 1, "t", "", "feature", "main", "x", "fea\nture")
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewCommandByKeyParsesTheKeyAndLeavesTheIdToTheHandler(t *testing.T) {
	cmd, err := file.NewCommandByKey(tenantText, "core", 42, "Add login", "alice", "feature", "main", "abc123", "feature")

	require.NoError(t, err)
	assert.Equal(t, "core", cmd.ProjectKey().String())
	assert.True(t, cmd.ProjectID().IsZero())
}

func TestNewCommandByKeyRefusesWhatCannotBeAKeyAsAProjectThatDoesNotExist(t *testing.T) {
	_, err := file.NewCommandByKey(tenantText, "Not A Key", 42, "Add login", "alice", "feature", "main", "abc123", "feature")

	require.ErrorIs(t, err, file.ErrUnknownProject)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewCommandByKeyRefusesAnEmptyKey(t *testing.T) {
	_, err := file.NewCommandByKey(tenantText, " ", 42, "Add login", "alice", "feature", "main", "abc123", "feature")

	require.ErrorIs(t, err, file.ErrInvalidCommand)
}
