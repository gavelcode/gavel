package issuetoken_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/application/issuetoken"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/user"
	apitokenvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/iam/iamtest"
	memiam "github.com/usegavel/gavel/core/iam/infrastructure/memory"
	"github.com/usegavel/gavel/core/shared/application/apperr"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

func seedUser(t *testing.T, users *memiam.UserRepository, active bool) user.User {
	t.Helper()
	return seedUserWithRole(t, users, active, uservo.RoleAdmin)
}

func seedUserWithRole(t *testing.T, users *memiam.UserRepository, active bool, role uservo.Role) user.User {
	t.Helper()
	tenantID := tenant.NewTenantID(uuid.New())
	email, _ := uservo.NewEmail("alice@example.com")
	hash, _ := uservo.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	foundUser, err := user.NewUser(tenantID, email, iamtest.UserDisplayName(t, "Alice"), role, hash, iamtest.PasswordChange(false), testTime)
	require.NoError(t, err)
	foundUser.ClearEvents()
	if !active {
		require.NoError(t, foundUser.Deactivate(testTime.Add(time.Minute)))
		foundUser.ClearEvents()
	}
	require.NoError(t, users.Save(context.Background(), foundUser))
	return foundUser
}

func TestExecuteIssuesToken(t *testing.T) {
	users := memiam.NewUserRepository()
	tokens := memiam.NewAPITokenRepository()
	secrets := memiam.NewFakeSecretGenerator()
	foundUser := seedUser(t, users, true)

	cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"ingest", "read"}, testTime, testTime.Add(30*24*time.Hour))
	require.NoError(t, err)

	result, err := issuetoken.NewHandler(users, tokens, secrets).Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.NotEmpty(t, result.TokenID)
	assert.Equal(t, foundUser.ID().String(), result.UserID)
	assert.Equal(t, "ci-bot", result.Name)
	assert.Equal(t, []string{"ingest", "read"}, result.Scopes)
	assert.NotEmpty(t, result.PlainSecret, "plaintext must be returned exactly once")
	assert.NotEmpty(t, result.TokenPrefix)
	require.Len(t, result.Events, 1)
	assert.Equal(t, apitoken.EventNameIssued, result.Events[0].Name)

	id, _ := apitokenvo.ParseAPITokenID(result.TokenID)
	saved, err := tokens.ByID(context.Background(), id)
	require.NoError(t, err)
	assert.False(t, saved.IsRevoked())
}

func TestExecuteRejectsInactiveUser(t *testing.T) {
	users := memiam.NewUserRepository()
	tokens := memiam.NewAPITokenRepository()
	secrets := memiam.NewFakeSecretGenerator()
	foundUser := seedUser(t, users, false)

	cmd, _ := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"ingest"}, testTime, testTime.Add(time.Hour))
	_, err := issuetoken.NewHandler(users, tokens, secrets).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
}

func TestExecuteRejectsMissingUser(t *testing.T) {
	users := memiam.NewUserRepository()
	tokens := memiam.NewAPITokenRepository()
	secrets := memiam.NewFakeSecretGenerator()

	cmd, _ := issuetoken.NewCommand(uuid.NewString(), "ci-bot", []string{"ingest"}, testTime, testTime.Add(time.Hour))
	_, err := issuetoken.NewHandler(users, tokens, secrets).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, user.ErrUserNotFound)
}

func TestExecuteRejectsUnknownScope(t *testing.T) {
	users := memiam.NewUserRepository()
	tokens := memiam.NewAPITokenRepository()
	secrets := memiam.NewFakeSecretGenerator()
	foundUser := seedUser(t, users, true)

	cmd, _ := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"write"}, testTime, testTime.Add(time.Hour))
	_, err := issuetoken.NewHandler(users, tokens, secrets).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name string
		fn   func() (issuetoken.Command, error)
	}{
		{name: "empty user", fn: func() (issuetoken.Command, error) {
			return issuetoken.NewCommand("", "n", []string{"read"}, testTime, time.Time{})
		}},
		{name: "empty name", fn: func() (issuetoken.Command, error) {
			return issuetoken.NewCommand(uuid.NewString(), "", []string{"read"}, testTime, time.Time{})
		}},
		{name: "empty scopes", fn: func() (issuetoken.Command, error) {
			return issuetoken.NewCommand(uuid.NewString(), "n", nil, testTime, time.Time{})
		}},
		{name: "zero time", fn: func() (issuetoken.Command, error) {
			return issuetoken.NewCommand(uuid.NewString(), "n", []string{"read"}, time.Time{}, time.Time{})
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.fn()
			require.Error(t, err)
			assert.ErrorIs(t, err, issuetoken.ErrInvalidCommand)
		})
	}
}

func TestExecuteGrantsScopesByRole(t *testing.T) {
	granted := map[string][]string{
		"admin":      {"read", "ingest", "project_sync", "admin"},
		"maintainer": {"read", "ingest"},
		"viewer":     {"read"},
	}
	roles := []uservo.Role{uservo.RoleAdmin, uservo.RoleMaintainer, uservo.RoleViewer}
	scopes := []apitokenvo.Scope{apitokenvo.ScopeIngest, apitokenvo.ScopeRead, apitokenvo.ScopeProjectSync, apitokenvo.ScopeAdmin}

	for _, role := range roles {
		for _, scope := range scopes {
			t.Run(role.String()+" asks "+scope.String(), func(t *testing.T) {
				users := memiam.NewUserRepository()
				tokens := memiam.NewAPITokenRepository()
				foundUser := seedUserWithRole(t, users, true, role)
				cmd, err := issuetoken.NewCommand(foundUser.ID().String(), "ci-bot", []string{"read", scope.String()}, testTime, time.Time{})
				require.NoError(t, err)

				_, err = issuetoken.NewHandler(users, tokens, memiam.NewFakeSecretGenerator()).Execute(context.Background(), cmd)

				saved, _, listErr := memiam.NewAPITokenFinder(tokens).ListOfUser(context.Background(), foundUser.ID(), 50, 0)
				require.NoError(t, listErr)
				if slices.Contains(granted[role.String()], scope.String()) {
					require.NoError(t, err)
					assert.Len(t, saved, 1)
					return
				}
				require.ErrorIs(t, err, apitokenvo.ErrScopeNotGrantable)
				assert.Equal(t, apperr.Forbidden, apperr.Of(err))
				assert.Contains(t, err.Error(), scope.String())
				assert.Contains(t, err.Error(), role.String())
				assert.Empty(t, saved, "a refused request must not leave a token behind")
			})
		}
	}
}
