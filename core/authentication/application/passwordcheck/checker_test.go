package passwordcheck_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/passwordcheck"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const (
	checkedPassword = "hunter22"
	wrongPassword   = "wrong-pass"
)

var admittanceNow = time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

type checking struct {
	credentials *memauth.PasswordCredentialRepository
	hasher      *memauth.FakeHasher
	userID      uservo.UserID
	clock       *clock
}

func newChecking(t *testing.T) checking {
	t.Helper()
	credentials := memauth.NewPasswordCredentialRepository()
	hasher := memauth.NewFakeHasher()
	userID := uservo.NewUserID(uuid.New())
	authenticationtest.Credential(t, credentials, hasher, userID, checkedPassword, false, admittanceNow)
	return checking{credentials: credentials, hasher: hasher, userID: userID, clock: &clock{now: admittanceNow.Add(time.Minute)}}
}

func (c checking) checkerWith(repo repositories.PasswordCredentialRepository, hasher services.PasswordHasher) *passwordcheck.Checker {
	return passwordcheck.NewChecker(repo, hasher, c.clock.Now)
}

func (c checking) checker() *passwordcheck.Checker { return c.checkerWith(c.credentials, c.hasher) }

func (c checking) check(t *testing.T, checker *passwordcheck.Checker, plain string) passwordcheck.Outcome {
	t.Helper()
	outcome, err := checker.Check(context.Background(), c.userID, plain)
	require.NoError(t, err)
	return outcome
}

func (c checking) stored(t *testing.T) passwordcredential.PasswordCredential {
	t.Helper()
	credential, err := c.credentials.ByUserID(context.Background(), c.userID)
	require.NoError(t, err)
	return credential
}

func TestAWrongPasswordIsCountedAndARightOneStartsTheCountOver(t *testing.T) {
	fixture := newChecking(t)
	checker := fixture.checker()

	assert.Equal(t, passwordcheck.WrongPassword, fixture.check(t, checker, wrongPassword).Result())
	stored := fixture.stored(t)
	assert.Equal(t, 1, stored.FailedAttempts())

	assert.Equal(t, passwordcheck.RightPassword, fixture.check(t, checker, checkedPassword).Result())
	stored = fixture.stored(t)
	assert.Zero(t, stored.FailedAttempts())
}

type countingSaves struct {
	repositories.PasswordCredentialRepository
	saves atomic.Int32
}

func (c *countingSaves) Save(ctx context.Context, credential passwordcredential.PasswordCredential) error {
	c.saves.Add(1)
	if err := c.PasswordCredentialRepository.Save(ctx, credential); err != nil {
		return fmt.Errorf("save the credential: %w", err)
	}
	return nil
}

func TestARightPasswordWithNoFailuresWritesNothing(t *testing.T) {
	fixture := newChecking(t)
	saves := &countingSaves{PasswordCredentialRepository: fixture.credentials}

	outcome := fixture.check(t, fixture.checkerWith(saves, fixture.hasher), checkedPassword)

	assert.Equal(t, passwordcheck.RightPassword, outcome.Result())
	assert.Zero(t, saves.saves.Load())
	credential := outcome.Credential()
	stored := fixture.stored(t)
	assert.Equal(t, stored.Version(), credential.Version())
}

func TestTheFailureIsStampedWithTheTimeOfTheFailureNotOfTheStart(t *testing.T) {
	fixture := newChecking(t)
	late := admittanceNow.Add(time.Hour)
	slow := &hookedHasher{FakeHasher: fixture.hasher, after: func() { fixture.clock.Set(late) }}

	fixture.check(t, fixture.checkerWith(fixture.credentials, slow), wrongPassword)

	credential := fixture.stored(t)
	assert.True(t, late.Equal(credential.LastFailureAt()), "stamped %s", credential.LastFailureAt())
}

func TestAfterTenFailuresEvenTheRightPasswordIsRefusedUntilTheLockEnds(t *testing.T) {
	fixture := newChecking(t)
	checker := fixture.checker()
	for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
		fixture.check(t, checker, wrongPassword)
	}
	failedAt := fixture.clock.Now()

	fixture.clock.Set(failedAt.Add(time.Minute))
	assert.Equal(t, passwordcheck.AttemptsRefused, fixture.check(t, checker, checkedPassword).Result())
	stored := fixture.stored(t)
	assert.Equal(t, passwordcredential.MaxFailedAttempts, stored.FailedAttempts(), "a refused attempt is not counted")

	fixture.clock.Set(failedAt.Add(passwordcredential.LockDuration))
	assert.Equal(t, passwordcheck.RightPassword, fixture.check(t, checker, checkedPassword).Result())
}

func TestWhenTheLockEndedTheCountStartsOverSoNineMistakesDoNotLockAgain(t *testing.T) {
	fixture := newChecking(t)
	checker := fixture.checker()
	for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
		fixture.check(t, checker, wrongPassword)
	}
	fixture.clock.Set(fixture.clock.Now().Add(passwordcredential.LockDuration))

	for i := 1; i < passwordcredential.MaxFailedAttempts; i++ {
		assert.Equal(t, passwordcheck.WrongPassword, fixture.check(t, checker, wrongPassword).Result(), "mistake %d after the lock", i)
	}
	assert.Equal(t, passwordcheck.RightPassword, fixture.check(t, checker, checkedPassword).Result(), "nine mistakes do not lock")

	for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
		fixture.check(t, checker, wrongPassword)
	}
	assert.Equal(t, passwordcheck.AttemptsRefused, fixture.check(t, checker, checkedPassword).Result(), "the tenth does")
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

type hookedHasher struct {
	*memauth.FakeHasher
	before   func()
	after    func()
	verifies atomic.Int32
}

func (h *hookedHasher) Verify(ctx context.Context, attempt string, hash password.PasswordHash) (bool, error) {
	h.verifies.Add(1)
	if h.before != nil {
		h.before()
	}
	verified, err := h.FakeHasher.Verify(ctx, attempt, hash)
	if h.after != nil {
		h.after()
	}
	if err != nil {
		return false, fmt.Errorf("verify with the fake hasher: %w", err)
	}
	return verified, nil
}

func (c checking) rivalFailure(t *testing.T) func() {
	t.Helper()
	return func() {
		stored := c.stored(t)
		require.NoError(t, stored.RecordFailure(c.clock.Now()))
		require.NoError(t, c.credentials.Save(context.Background(), stored))
	}
}

func TestARightPasswordIsNotRefusedBecauseSomebodyElseWroteAtTheSameMoment(t *testing.T) {
	fixture := newChecking(t)
	fixture.rivalFailure(t)()
	counting := &hookedHasher{FakeHasher: fixture.hasher}
	rival := &rivalWrites{PasswordCredentialRepository: fixture.credentials, rival: fixture.rivalFailure(t), times: 2}

	outcome := fixture.check(t, fixture.checkerWith(rival, counting), checkedPassword)

	assert.Equal(t, passwordcheck.RightPassword, outcome.Result())
	assert.Equal(t, int32(1), counting.verifies.Load(), "a conflict reads again and does not verify again")
}

func TestWhenTheConflictsDoNotStopTheAttemptIsRefused(t *testing.T) {
	fixture := newChecking(t)
	fixture.rivalFailure(t)()
	rival := &rivalWrites{PasswordCredentialRepository: fixture.credentials, rival: fixture.rivalFailure(t), times: 1000}

	assert.Equal(t, passwordcheck.AttemptsRefused, fixture.check(t, fixture.checkerWith(rival, fixture.hasher), checkedPassword).Result())
}

func TestAPasswordThatChangedWhileItWasCheckedIsRefusedEvenIfItWasRight(t *testing.T) {
	fixture := newChecking(t)
	changing := &hookedHasher{FakeHasher: fixture.hasher}
	changing.after = func() {
		stored := fixture.stored(t)
		newHash, err := fixture.hasher.Hash(context.Background(), authenticationtest.Password(t, "brand-new-pass"))
		require.NoError(t, err)
		require.NoError(t, stored.Change(newHash, admittanceNow.Add(time.Second)))
		require.NoError(t, fixture.credentials.Save(context.Background(), stored))
	}

	assert.Equal(t, passwordcheck.AttemptsRefused, fixture.check(t, fixture.checkerWith(fixture.credentials, changing), checkedPassword).Result())
}

func TestAPasswordRightButLockedByTheTimeItWasCheckedIsRefused(t *testing.T) {
	fixture := newChecking(t)
	locking := &hookedHasher{FakeHasher: fixture.hasher}
	locking.after = func() {
		for i := 0; i < passwordcredential.MaxFailedAttempts; i++ {
			fixture.rivalFailure(t)()
		}
	}

	assert.Equal(t, passwordcheck.AttemptsRefused, fixture.check(t, fixture.checkerWith(fixture.credentials, locking), checkedPassword).Result())
}

func TestThirtyRightPasswordsAtOnceAllEnter(t *testing.T) {
	fixture := newChecking(t)
	checker := fixture.checker()
	outcomes := make([]passwordcheck.CheckResult, 30)
	var group sync.WaitGroup
	for index := range outcomes {
		group.Add(1)
		go func() {
			defer group.Done()
			outcome, err := checker.Check(context.Background(), fixture.userID, checkedPassword)
			assert.NoError(t, err)
			outcomes[index] = outcome.Result()
		}()
	}
	group.Wait()

	for i, result := range outcomes {
		assert.Equal(t, passwordcheck.RightPassword, result, "login %d", i)
	}
}

func TestSixtyWrongPasswordsAtOnceCountOnlyTenAndTheRightOneAfterThemIsRefused(t *testing.T) {
	fixture := newChecking(t)
	slots := make(chan struct{}, 4)
	slow := &hookedHasher{FakeHasher: fixture.hasher}
	slow.before = func() {
		slots <- struct{}{}
		time.Sleep(2 * time.Millisecond)
	}
	slow.after = func() { <-slots }
	checker := fixture.checkerWith(fixture.credentials, slow)
	var wrong, refused atomic.Int32
	var group sync.WaitGroup
	for range 60 {
		group.Add(1)
		go func() {
			defer group.Done()
			outcome, err := checker.Check(context.Background(), fixture.userID, wrongPassword)
			assert.NoError(t, err)
			switch outcome.Result() {
			case passwordcheck.WrongPassword:
				wrong.Add(1)
			case passwordcheck.AttemptsRefused:
				refused.Add(1)
			case passwordcheck.RightPassword:
				assert.Fail(t, "a wrong password entered")
			}
		}()
	}
	group.Wait()

	assert.Equal(t, int32(passwordcredential.MaxFailedAttempts), wrong.Load(), "only the first ten are told they were wrong")
	assert.Equal(t, int32(50), refused.Load())
	assert.Equal(t, passwordcheck.AttemptsRefused, fixture.check(t, checker, checkedPassword).Result())
}
