package changepassword_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/changepassword"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var (
	testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
)

const validSession = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

type setup struct {
	credentials *memauth.PasswordCredentialRepository
	sessions    *memauth.SessionRepository
	hasher      *memauth.FakeHasher
	userID      uservo.UserID
	handler     *changepassword.Handler
}

func newSetup(t *testing.T, mustChange bool) *setup {
	t.Helper()
	credentials := memauth.NewPasswordCredentialRepository()
	sessions := memauth.NewSessionRepository()
	hasher := memauth.NewFakeHasher()

	userID := uservo.NewUserID(uuid.New())
	initial, err := password.NewPassword("hunter22")
	require.NoError(t, err)
	hash, err := hasher.Hash(context.Background(), initial)
	require.NoError(t, err)
	credential, err := passwordcredential.NewPasswordCredential(userID, hash, mustChange, testTime)
	require.NoError(t, err)
	require.NoError(t, credentials.Save(context.Background(), credential))

	return &setup{
		credentials: credentials,
		sessions:    sessions,
		hasher:      hasher,
		userID:      userID,
		handler:     changepassword.NewHandler(credentials, sessions, hasher),
	}
}

func TestExecuteChangesPassword(t *testing.T) {
	setup := newSetup(t, true)

	sess := authenticationtest.NewSession(t, validSession, setup.userID, testTime, testTime.Add(time.Hour))
	sess.ClearEvents()
	require.NoError(t, setup.sessions.Save(context.Background(), sess))

	cmd, err := changepassword.NewCommand(setup.userID.String(), "hunter22", "newPassword!", testTime.Add(time.Minute))
	require.NoError(t, err)
	result, err := setup.handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, setup.userID.String(), result.UserID)
	require.Len(t, result.Events, 1)
	assert.Equal(t, passwordcredential.EventNamePasswordChanged, result.Events[0].Name)

	got, err := setup.credentials.ByUserID(context.Background(), setup.userID)
	require.NoError(t, err)
	assert.False(t, got.MustChange(), "changing the password must clear must-change")
	assert.Equal(t, testTime.Add(time.Minute), got.ChangedAt())

	ok, err := setup.hasher.Verify(context.Background(), "newPassword!", got.Hash())
	require.NoError(t, err)
	assert.True(t, ok)

	_, err = setup.sessions.ByTokenHash(context.Background(), sess.TokenHash())
	require.Error(t, err, "sessions must be wiped on password change")
}

func TestExecuteRejectsWrongCurrentPassword(t *testing.T) {
	setup := newSetup(t, false)
	cmd, err := changepassword.NewCommand(setup.userID.String(), "wrong", "newPassword!", testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, changepassword.ErrCurrentPasswordWrong)
}

func TestExecuteRejectsMissingUser(t *testing.T) {
	setup := newSetup(t, false)
	cmd, err := changepassword.NewCommand(uuid.NewString(), "hunter22", "newPassword!", testTime.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, passwordcredential.ErrNotFound)
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	cases := []struct {
		name        string
		userID      string
		current     string
		newPassword string
		at          time.Time
	}{
		{name: "empty user", userID: "", current: "old", newPassword: "newPassword!", at: testTime},
		{name: "empty current", userID: uuid.NewString(), current: "", newPassword: "newPassword!", at: testTime},
		{name: "short new", userID: uuid.NewString(), current: "old", newPassword: "short", at: testTime},
		{name: "same as current", userID: uuid.NewString(), current: "samepass", newPassword: "samepass", at: testTime},
		{name: "zero time", userID: uuid.NewString(), current: "old", newPassword: "newPassword!", at: time.Time{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := changepassword.NewCommand(tc.userID, tc.current, tc.newPassword, tc.at)
			require.Error(t, err)
			assert.ErrorIs(t, err, changepassword.ErrInvalidCommand)
		})
	}
}

func TestAWrongCurrentPasswordIsCountedLikeAWrongPasswordAtLogin(t *testing.T) {
	setup := newSetup(t, false)
	wrong, err := changepassword.NewCommand(setup.userID.String(), "not-the-one", "newPassword!", testTime.Add(time.Minute))
	require.NoError(t, err)

	_, err = setup.handler.Execute(context.Background(), wrong)

	require.ErrorIs(t, err, changepassword.ErrCurrentPasswordWrong)
	stored, err := setup.credentials.ByUserID(context.Background(), setup.userID)
	require.NoError(t, err)
	assert.Equal(t, 1, stored.FailedAttempts())
}

func TestAfterTenWrongCurrentPasswordsTheRightOneIsRefusedForFifteenMinutes(t *testing.T) {
	setup := newSetup(t, false)
	last := testTime
	for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
		last = testTime.Add(time.Duration(i) * time.Second)
		wrong, err := changepassword.NewCommand(setup.userID.String(), "not-the-one", "newPassword!", last)
		require.NoError(t, err)
		_, err = setup.handler.Execute(context.Background(), wrong)
		require.ErrorIs(t, err, changepassword.ErrCurrentPasswordWrong)
	}

	right, err := changepassword.NewCommand(setup.userID.String(), "hunter22", "newPassword!", last.Add(time.Minute))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), right)
	require.ErrorIs(t, err, changepassword.ErrCurrentPasswordWrong, "the right password is refused while the credential refuses attempts")

	later, err := changepassword.NewCommand(setup.userID.String(), "hunter22", "newPassword!", last.Add(passwordcredential.LockDuration))
	require.NoError(t, err)
	_, err = setup.handler.Execute(context.Background(), later)
	require.NoError(t, err)
}
