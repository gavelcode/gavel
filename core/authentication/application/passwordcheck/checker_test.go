package passwordcheck_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/passwordcheck"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const checkedPassword = "hunter22"

type checking struct {
	credentials *memauth.PasswordCredentialRepository
	hasher      *memauth.FakeHasher
	userID      uservo.UserID
}

func newChecking(t *testing.T) checking {
	t.Helper()
	credentials := memauth.NewPasswordCredentialRepository()
	hasher := memauth.NewFakeHasher()
	userID := uservo.NewUserID(uuid.New())
	authenticationtest.Credential(t, credentials, hasher, userID, checkedPassword, false, admittanceNow)
	return checking{credentials: credentials, hasher: hasher, userID: userID}
}

func (c checking) checker(repo repositories.PasswordCredentialRepository) *passwordcheck.Checker {
	return passwordcheck.NewChecker(repo, c.hasher)
}

func (c checking) stored(t *testing.T) passwordcredential.PasswordCredential {
	t.Helper()
	credential, err := c.credentials.ByUserID(context.Background(), c.userID)
	require.NoError(t, err)
	return credential
}

func (c checking) failedAttempts(t *testing.T) int {
	t.Helper()
	credential := c.stored(t)
	return credential.FailedAttempts()
}

func TestAWrongPasswordIsCountedAndARightOneStartsTheCountOver(t *testing.T) {
	fixture := newChecking(t)
	checker := fixture.checker(fixture.credentials)

	outcome, err := checker.Check(context.Background(), fixture.userID, "wrong-pass", admittanceNow)
	require.NoError(t, err)
	assert.Equal(t, passwordcheck.WrongPassword, outcome.Result())
	assert.Equal(t, 1, fixture.failedAttempts(t))

	outcome, err = checker.Check(context.Background(), fixture.userID, checkedPassword, admittanceNow.Add(time.Second))
	require.NoError(t, err)
	assert.Equal(t, passwordcheck.RightPassword, outcome.Result())
	assert.Zero(t, fixture.failedAttempts(t))
}

func TestAfterTenFailuresEvenTheRightPasswordIsRefusedUntilTheLockEnds(t *testing.T) {
	fixture := newChecking(t)
	checker := fixture.checker(fixture.credentials)
	for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
		_, err := checker.Check(context.Background(), fixture.userID, "wrong-pass", admittanceNow)
		require.NoError(t, err)
	}

	outcome, err := checker.Check(context.Background(), fixture.userID, checkedPassword, admittanceNow.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, passwordcheck.AttemptsRefused, outcome.Result())
	assert.Equal(t, passwordcredential.MaxFailedAttempts, fixture.failedAttempts(t), "a refused attempt is not counted")

	outcome, err = checker.Check(context.Background(), fixture.userID, checkedPassword, admittanceNow.Add(passwordcredential.LockDuration))
	require.NoError(t, err)
	assert.Equal(t, passwordcheck.RightPassword, outcome.Result())
}

func TestWhenTheLockEndedTheCountStartsOverSoNineMistakesDoNotLockAgain(t *testing.T) {
	fixture := newChecking(t)
	checker := fixture.checker(fixture.credentials)
	for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
		_, err := checker.Check(context.Background(), fixture.userID, "wrong-pass", admittanceNow)
		require.NoError(t, err)
	}
	after := admittanceNow.Add(passwordcredential.LockDuration)

	for i := 1; i < passwordcredential.MaxFailedAttempts; i++ {
		outcome, err := checker.Check(context.Background(), fixture.userID, "wrong-pass", after.Add(time.Duration(i)*time.Second))
		require.NoError(t, err)
		assert.Equal(t, passwordcheck.WrongPassword, outcome.Result(), "mistake %d after the lock", i)
	}
	outcome, err := checker.Check(context.Background(), fixture.userID, checkedPassword, after.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, passwordcheck.RightPassword, outcome.Result(), "nine mistakes do not lock")

	for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
		_, err := checker.Check(context.Background(), fixture.userID, "wrong-pass", after.Add(time.Hour))
		require.NoError(t, err)
	}
	outcome, err = checker.Check(context.Background(), fixture.userID, checkedPassword, after.Add(time.Hour+time.Second))
	require.NoError(t, err)
	assert.Equal(t, passwordcheck.AttemptsRefused, outcome.Result(), "the tenth does")
}

type rivalWrites struct {
	repositories.PasswordCredentialRepository
	rival func()
	times int
}

func (r *rivalWrites) Save(ctx context.Context, credential passwordcredential.PasswordCredential) error {
	if r.times > 0 {
		r.times--
		r.rival()
		return passwordcredential.ErrConcurrentUpdate
	}
	if err := r.PasswordCredentialRepository.Save(ctx, credential); err != nil {
		return fmt.Errorf("save the credential: %w", err)
	}
	return nil
}

func (c checking) rivalAttempt(t *testing.T) func() {
	t.Helper()
	return func() {
		stored := c.stored(t)
		require.NoError(t, stored.RecordAttempt(admittanceNow))
		require.NoError(t, c.credentials.Save(context.Background(), stored))
	}
}

func TestARightPasswordIsNotRefusedBecauseSomebodyElseWroteAtTheSameMoment(t *testing.T) {
	fixture := newChecking(t)
	rival := &rivalWrites{PasswordCredentialRepository: fixture.credentials, rival: fixture.rivalAttempt(t), times: 2}

	outcome, err := fixture.checker(rival).Check(context.Background(), fixture.userID, checkedPassword, admittanceNow.Add(time.Second))

	require.NoError(t, err)
	assert.Equal(t, passwordcheck.RightPassword, outcome.Result())
}

func TestWhenTheConflictsDoNotStopTheAttemptIsRefused(t *testing.T) {
	fixture := newChecking(t)
	rival := &rivalWrites{PasswordCredentialRepository: fixture.credentials, rival: fixture.rivalAttempt(t), times: 1000}

	outcome, err := fixture.checker(rival).Check(context.Background(), fixture.userID, checkedPassword, admittanceNow.Add(time.Second))

	require.NoError(t, err)
	assert.Equal(t, passwordcheck.AttemptsRefused, outcome.Result())
}

func TestAPasswordThatChangedWhileItWasCheckedIsRefusedEvenIfItWasRight(t *testing.T) {
	fixture := newChecking(t)
	changing := &changesWhileVerifying{FakeHasher: fixture.hasher}
	changing.change = func() {
		stored := fixture.stored(t)
		newHash, err := fixture.hasher.Hash(context.Background(), authenticationtest.Password(t, "brand-new-pass"))
		require.NoError(t, err)
		require.NoError(t, stored.Change(newHash, admittanceNow.Add(time.Second)))
		require.NoError(t, fixture.credentials.Save(context.Background(), stored))
	}

	outcome, err := passwordcheck.NewChecker(fixture.credentials, changing).Check(context.Background(), fixture.userID, checkedPassword, admittanceNow.Add(time.Minute))

	require.NoError(t, err)
	assert.Equal(t, passwordcheck.AttemptsRefused, outcome.Result())
}

type changesWhileVerifying struct {
	*memauth.FakeHasher
	change func()
}

func (h *changesWhileVerifying) Verify(ctx context.Context, attempt string, hash password.PasswordHash) (bool, error) {
	verified, err := h.FakeHasher.Verify(ctx, attempt, hash)
	h.change()
	if err != nil {
		return false, fmt.Errorf("verify with the fake hasher: %w", err)
	}
	return verified, nil
}

var admittanceNow = time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
