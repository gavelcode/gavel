package passwordcredential_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

const (
	firstHash  = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g"
	secondHash = "$argon2id$v=19$m=65536,t=3,p=4$b3RoZXJzYWx0b3RoZXI$b3RoZXJrZXlvdGhlcmtleW90aGVya2V5b3RoZXI"
)

func hash(t *testing.T, encoded string) password.PasswordHash {
	t.Helper()
	parsed, err := password.NewPasswordHash(encoded)
	require.NoError(t, err)
	return parsed
}

func newCredential(t *testing.T, mustChange bool) passwordcredential.PasswordCredential {
	t.Helper()
	build := passwordcredential.NewChosenPasswordCredential
	if mustChange {
		build = passwordcredential.NewTemporaryPasswordCredential
	}
	credential, err := build(uservo.NewUserID(uuid.New()), hash(t, firstHash), testTime)
	require.NoError(t, err)
	credential.ClearEvents()
	return credential
}

func TestNewChosenPasswordCredentialIsSettled(t *testing.T) {
	credential, err := passwordcredential.NewChosenPasswordCredential(uservo.NewUserID(uuid.New()), hash(t, firstHash), testTime)

	require.NoError(t, err)
	assert.False(t, credential.MustChange())
}

func TestNewTemporaryPasswordCredentialMustBeChanged(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())

	credential, err := passwordcredential.NewTemporaryPasswordCredential(userID, hash(t, firstHash), testTime)

	require.NoError(t, err)
	assert.True(t, userID.Equal(credential.UserID()))
	assert.True(t, hash(t, firstHash).Equal(credential.Hash()))
	assert.True(t, credential.MustChange())
	assert.Equal(t, testTime, credential.ChangedAt())
	assert.Equal(t, 0, credential.FailedAttempts())
	assert.True(t, credential.LastFailureAt().IsZero())
	assert.Equal(t, 0, credential.Version())
}

func TestNewPasswordCredentialRefusesWhatIsMissing(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())
	tests := []struct {
		name   string
		userID uservo.UserID
		hash   password.PasswordHash
		at     time.Time
	}{
		{name: "no user", userID: uservo.UserID{}, hash: hash(t, firstHash), at: testTime},
		{name: "no hash", userID: userID, hash: password.PasswordHash{}, at: testTime},
		{name: "no time", userID: userID, hash: hash(t, firstHash), at: time.Time{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := passwordcredential.NewTemporaryPasswordCredential(tc.userID, tc.hash, tc.at)
			require.ErrorIs(t, err, password.ErrInvalid)
			_, err = passwordcredential.NewChosenPasswordCredential(tc.userID, tc.hash, tc.at)
			require.ErrorIs(t, err, password.ErrInvalid)
		})
	}
}

func TestChangeReplacesTheHashClearsTheMarkAndTheAttempts(t *testing.T) {
	credential := newCredential(t, true)
	require.NoError(t, credential.RecordFailure(testTime.Add(time.Minute)))
	changedAt := testTime.Add(time.Hour)

	require.NoError(t, credential.Change(hash(t, secondHash), changedAt))

	assert.True(t, hash(t, secondHash).Equal(credential.Hash()))
	assert.False(t, credential.MustChange())
	assert.Equal(t, changedAt, credential.ChangedAt())
	assert.Equal(t, 0, credential.FailedAttempts())
	events := credential.Events()
	require.Len(t, events, 1)
	changed, ok := events[0].(passwordcredential.PasswordChanged)
	require.True(t, ok)
	assert.True(t, credential.UserID().Equal(changed.UserID()))
	assert.Equal(t, changedAt, changed.OccurredAt())
}

func TestChangeRefusesTheSameHashAndAZeroTime(t *testing.T) {
	credential := newCredential(t, false)

	require.ErrorIs(t, credential.Change(hash(t, firstHash), testTime.Add(time.Hour)), password.ErrInvalid)
	require.ErrorIs(t, credential.Change(hash(t, secondHash), time.Time{}), password.ErrInvalid)
	require.ErrorIs(t, credential.Change(password.PasswordHash{}, testTime.Add(time.Hour)), password.ErrInvalid)
	assert.True(t, hash(t, firstHash).Equal(credential.Hash()))
}

func TestReplaceWithTemporaryMustBeChangedAtTheNextLogin(t *testing.T) {
	credential := newCredential(t, false)
	require.NoError(t, credential.RecordFailure(testTime.Add(time.Minute)))
	replacedAt := testTime.Add(2 * time.Hour)

	require.NoError(t, credential.ReplaceWithTemporary(hash(t, secondHash), replacedAt))

	assert.True(t, hash(t, secondHash).Equal(credential.Hash()))
	assert.True(t, credential.MustChange())
	assert.Equal(t, replacedAt, credential.ChangedAt())
	assert.Equal(t, 0, credential.FailedAttempts())
	events := credential.Events()
	require.Len(t, events, 1)
	_, ok := events[0].(passwordcredential.PasswordReplaced)
	assert.True(t, ok)
	require.ErrorIs(t, credential.ReplaceWithTemporary(hash(t, firstHash), time.Time{}), password.ErrInvalid)
}

func TestRecordFailureCountsAndClearAttemptsForgets(t *testing.T) {
	credential := newCredential(t, false)
	first := testTime.Add(time.Minute)
	second := testTime.Add(2 * time.Minute)

	require.NoError(t, credential.RecordFailure(first))
	require.NoError(t, credential.RecordFailure(second))

	assert.Equal(t, 2, credential.FailedAttempts())
	assert.Equal(t, second, credential.LastFailureAt())

	credential.ClearAttempts()

	assert.Equal(t, 0, credential.FailedAttempts())
	assert.True(t, credential.LastFailureAt().IsZero())
	require.ErrorIs(t, credential.RecordFailure(time.Time{}), password.ErrInvalid)
}

func TestReconstitutePasswordCredentialKeepsWhatWasStored(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())
	last := testTime.Add(time.Hour)

	credential, err := passwordcredential.ReconstitutePasswordCredential(userID, hash(t, firstHash), password.TemporaryOrigin(), testTime, 4, last, 7)

	require.NoError(t, err)
	assert.True(t, userID.Equal(credential.UserID()))
	assert.True(t, credential.MustChange())
	assert.Equal(t, 4, credential.FailedAttempts())
	assert.Equal(t, last, credential.LastFailureAt())
	assert.Equal(t, 7, credential.Version())
	assert.Empty(t, credential.Events())
}

func TestReconstitutePasswordCredentialRefusesAnUnknownOrigin(t *testing.T) {
	_, err := passwordcredential.ReconstitutePasswordCredential(
		uservo.NewUserID(uuid.New()), hash(t, firstHash), password.Origin{}, testTime, 0, time.Time{}, 1)

	require.ErrorIs(t, err, password.ErrInvalid)
}

func TestReconstitutePasswordCredentialRefusesWhatCannotBeStored(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())
	tests := []struct {
		name     string
		userID   uservo.UserID
		hash     password.PasswordHash
		changed  time.Time
		attempts int
		version  int
	}{
		{name: "no user", userID: uservo.UserID{}, hash: hash(t, firstHash), changed: testTime, version: 1},
		{name: "no hash", userID: userID, hash: password.PasswordHash{}, changed: testTime, version: 1},
		{name: "no change time", userID: userID, hash: hash(t, firstHash), version: 1},
		{name: "negative attempts", userID: userID, hash: hash(t, firstHash), changed: testTime, attempts: -1, version: 1},
		{name: "version zero", userID: userID, hash: hash(t, firstHash), changed: testTime, version: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := passwordcredential.ReconstitutePasswordCredential(tc.userID, tc.hash, password.ChosenOrigin(), tc.changed, tc.attempts, time.Time{}, tc.version)
			require.ErrorIs(t, err, password.ErrInvalid)
		})
	}
}

func TestTheCredentialIsRefusedForFifteenMinutesAfterTenFailuresInARow(t *testing.T) {
	require.Equal(t, 10, passwordcredential.MaxFailedAttempts)
	require.Equal(t, 15*time.Minute, passwordcredential.LockDuration)
	credential := newCredential(t, false)
	last := testTime
	for attempt := 1; attempt <= passwordcredential.MaxFailedAttempts; attempt++ {
		assert.False(t, credential.RefusesAttemptsAt(last), "before attempt %d is recorded", attempt)
		last = testTime.Add(time.Duration(attempt) * time.Minute)
		require.NoError(t, credential.RecordFailure(last))
	}

	assert.True(t, credential.RefusesAttemptsAt(last))
	assert.True(t, credential.RefusesAttemptsAt(last.Add(passwordcredential.LockDuration-time.Second)))
	assert.False(t, credential.RefusesAttemptsAt(last.Add(passwordcredential.LockDuration)))
}

func TestNineFailuresDoNotRefuseTheCredential(t *testing.T) {
	credential := newCredential(t, false)
	for attempt := 1; attempt < passwordcredential.MaxFailedAttempts; attempt++ {
		require.NoError(t, credential.RecordFailure(testTime))
	}

	assert.False(t, credential.RefusesAttemptsAt(testTime))
}

func TestClearingTheAttemptsLiftsTheRefusal(t *testing.T) {
	credential := newCredential(t, false)
	for attempt := 1; attempt <= passwordcredential.MaxFailedAttempts; attempt++ {
		require.NoError(t, credential.RecordFailure(testTime))
	}

	credential.ClearAttempts()

	assert.False(t, credential.RefusesAttemptsAt(testTime))
	assert.Zero(t, credential.FailedAttempts())
}

func TestAnAttemptAfterTheLockEndedStartsTheCountOver(t *testing.T) {
	credential := newCredential(t, false)
	for attempt := 0; attempt < passwordcredential.MaxFailedAttempts; attempt++ {
		require.NoError(t, credential.RecordFailure(testTime))
	}
	after := testTime.Add(passwordcredential.LockDuration)

	require.NoError(t, credential.RecordFailure(after))

	assert.Equal(t, 1, credential.FailedAttempts())
	assert.False(t, credential.RefusesAttemptsAt(after))
	assert.Equal(t, after, credential.LastFailureAt())
}

func TestNewPasswordCredentialRecordsThatAPasswordWasSet(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())

	credential, err := passwordcredential.NewTemporaryPasswordCredential(userID, hash(t, firstHash), testTime)

	require.NoError(t, err)
	events := credential.Events()
	require.Len(t, events, 1)
	set, ok := events[0].(passwordcredential.PasswordSet)
	require.True(t, ok, "got %T", events[0])
	assert.True(t, userID.Equal(set.UserID()))
	assert.Equal(t, testTime, set.OccurredAt())
	assert.Equal(t, passwordcredential.EventNamePasswordSet, set.EventName())
}

func TestReconstitutePasswordCredentialRecordsNothing(t *testing.T) {
	credential, err := passwordcredential.ReconstitutePasswordCredential(
		uservo.NewUserID(uuid.New()), hash(t, firstHash), password.ChosenOrigin(), testTime, 0, time.Time{}, 1)

	require.NoError(t, err)
	assert.Empty(t, credential.Events())
}

func TestLockAdviceSaysHowLongTheLockLasts(t *testing.T) {
	assert.Equal(t, "try again in 15 minutes", passwordcredential.LockAdvice)
}

func TestReconstitutePasswordCredentialRefusesFailuresWithoutTheTimeOfTheLastOne(t *testing.T) {
	for _, attempts := range []int{1, passwordcredential.MaxFailedAttempts} {
		_, err := passwordcredential.ReconstitutePasswordCredential(
			uservo.NewUserID(uuid.New()), hash(t, firstHash), password.ChosenOrigin(), testTime, attempts, time.Time{}, 1)

		require.ErrorIs(t, err, password.ErrInvalid, "%d failures", attempts)
	}
}
