package services_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const knownHash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g"

var admittanceNow = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func credentialChangedAt(t *testing.T, userID uservo.UserID, mustChange bool, changedAt time.Time) passwordcredential.PasswordCredential {
	t.Helper()
	hash, err := password.NewPasswordHash(knownHash)
	require.NoError(t, err)
	build := passwordcredential.NewChosenPasswordCredential
	if mustChange {
		build = passwordcredential.NewTemporaryPasswordCredential
	}
	credential, err := build(userID, hash, changedAt)
	require.NoError(t, err)
	return credential
}

func sessionOf(t *testing.T, userID uservo.UserID, createdAt, expiresAt, passwordSetAt time.Time) session.Session {
	t.Helper()
	token, err := sessionvo.NewToken("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)
	opened, err := session.NewSession(token, userID, createdAt, expiresAt, passwordSetAt)
	require.NoError(t, err)
	return opened
}

func tokenOf(t *testing.T, userID uservo.UserID, expiresAt time.Time) apitoken.APIToken {
	t.Helper()
	secret, err := apitokenvo.NewSecret("gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)
	issued, err := apitoken.NewAPIToken(secret, tenantvo.NewTenantID(uuid.New()), userID,
		authenticationtest.APITokenName(t, "ci"), apitokenvo.Scopes{apitokenvo.ScopeRead}, admittanceNow.Add(-time.Hour), expiresAt)
	require.NoError(t, err)
	return issued
}

func TestAdmitLoginRefusesWhoIsNotAdmittedAndFlagsWhoMustChangeThePassword(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())

	assert.Equal(t, services.Refused, services.AdmitLogin(false, credentialChangedAt(t, userID, false, admittanceNow), admittanceNow))
	assert.Equal(t, services.Admitted, services.AdmitLogin(true, credentialChangedAt(t, userID, false, admittanceNow), admittanceNow))
	assert.Equal(t, services.ChangePasswordOnly, services.AdmitLogin(true, credentialChangedAt(t, userID, true, admittanceNow), admittanceNow))
}

func TestAdmitSession(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())
	opened := admittanceNow.Add(-time.Hour)
	setAt := opened.Add(-time.Hour)
	longBefore := setAt.Add(-24 * time.Hour)
	live := sessionOf(t, userID, opened, admittanceNow.Add(time.Hour), setAt)
	tests := []struct {
		name        string
		admitted    bool
		activeSince time.Time
		credential  passwordcredential.PasswordCredential
		session     session.Session
		at          time.Time
		want        services.Verdict
	}{
		{"admitted", true, longBefore, credentialChangedAt(t, userID, false, setAt), live, admittanceNow, services.Admitted},
		{"member not admitted", false, longBefore, credentialChangedAt(t, userID, false, setAt), live, admittanceNow, services.Refused},
		{"opened with a password that was later replaced", true, longBefore, credentialChangedAt(t, userID, false, setAt.Add(time.Minute)), live, admittanceNow, services.Refused},
		{"opened with a password set after the session began", true, longBefore, credentialChangedAt(t, userID, false, opened.Add(time.Minute)), sessionOf(t, userID, opened, admittanceNow.Add(time.Hour), opened.Add(time.Minute)), admittanceNow, services.Admitted},
		{"carries a password set later than the credential says", true, longBefore, credentialChangedAt(t, userID, false, setAt.Add(-time.Minute)), live, admittanceNow, services.Refused},
		{"expired", true, longBefore, credentialChangedAt(t, userID, false, setAt), live, admittanceNow.Add(2 * time.Hour), services.Refused},
		{"must change the password", true, longBefore, credentialChangedAt(t, userID, true, setAt), live, admittanceNow, services.ChangePasswordOnly},
		{"opened before the member was activated again", true, opened.Add(time.Minute), credentialChangedAt(t, userID, false, setAt), live, admittanceNow, services.Refused},
		{"opened at the moment the member was activated again", true, opened, credentialChangedAt(t, userID, false, setAt), live, admittanceNow, services.Admitted},
		{"opened after the member was activated again", true, opened.Add(-time.Minute), credentialChangedAt(t, userID, false, setAt), live, admittanceNow, services.Admitted},
		{"must change but not admitted", false, longBefore, credentialChangedAt(t, userID, true, setAt), live, admittanceNow, services.Refused},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, services.AdmitSession(tc.admitted, tc.activeSince, tc.credential, tc.session, tc.at))
		})
	}
}

func TestAdmitSessionRefusesARevokedSession(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())
	opened := sessionOf(t, userID, admittanceNow.Add(-time.Hour), admittanceNow.Add(time.Hour), admittanceNow.Add(-2*time.Hour))
	require.NoError(t, opened.Revoke(admittanceNow))

	assert.Equal(t, services.Refused, services.AdmitSession(true, admittanceNow.Add(-24*time.Hour), credentialChangedAt(t, userID, false, admittanceNow.Add(-2*time.Hour)), opened, admittanceNow))
}

func TestAdmitTokenSurvivesAPasswordChange(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())
	token := tokenOf(t, userID, time.Time{})

	verdict := services.AdmitToken(true, credentialChangedAt(t, userID, false, admittanceNow), token, admittanceNow)

	assert.Equal(t, services.Admitted, verdict, "the password changed after the token was issued")
}

func TestAdmitToken(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())
	revoked := tokenOf(t, userID, time.Time{})
	require.NoError(t, revoked.Revoke(admittanceNow.Add(-time.Minute)))
	tests := []struct {
		name       string
		admitted   bool
		credential passwordcredential.PasswordCredential
		token      apitoken.APIToken
		want       services.Verdict
	}{
		{"admitted", true, credentialChangedAt(t, userID, false, admittanceNow), tokenOf(t, userID, admittanceNow.Add(time.Hour)), services.Admitted},
		{"member not admitted", false, credentialChangedAt(t, userID, false, admittanceNow), tokenOf(t, userID, time.Time{}), services.Refused},
		{"expired", true, credentialChangedAt(t, userID, false, admittanceNow), tokenOf(t, userID, admittanceNow.Add(-time.Minute)), services.Refused},
		{"revoked", true, credentialChangedAt(t, userID, false, admittanceNow), revoked, services.Refused},
		{"must change the password", true, credentialChangedAt(t, userID, true, admittanceNow), tokenOf(t, userID, time.Time{}), services.ChangePasswordOnly},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, services.AdmitToken(tc.admitted, tc.credential, tc.token, admittanceNow))
		})
	}
}

func TestAdmitIssuingATokenNeedsAnAdmittedMemberWhoDoesNotHaveToChangeThePassword(t *testing.T) {
	userID := uservo.NewUserID(uuid.New())

	assert.Equal(t, services.Admitted, services.AdmitIssuingToken(true, credentialChangedAt(t, userID, false, admittanceNow)))
	assert.Equal(t, services.Refused, services.AdmitIssuingToken(false, credentialChangedAt(t, userID, false, admittanceNow)))
	assert.Equal(t, services.ChangePasswordOnly, services.AdmitIssuingToken(true, credentialChangedAt(t, userID, true, admittanceNow)))
}

func TestVerdictsReadAsWords(t *testing.T) {
	assert.Equal(t, "refused", services.Refused.String())
	assert.Equal(t, "admitted", services.Admitted.String())
	assert.Equal(t, "change-password-only", services.ChangePasswordOnly.String())
}

func TestOnlyReadingChangingAndLeavingArePermittedWhileThePasswordMustChange(t *testing.T) {
	permitted := []services.Operation{services.ReadOwnProfile, services.ChangeOwnPassword, services.EndOwnSession}
	for _, operation := range permitted {
		assert.True(t, services.PermittedWhileChangingPassword(operation), string(operation))
	}
	assert.False(t, services.PermittedWhileChangingPassword(services.Operation("")), "an operation nobody named is refused")
	assert.False(t, services.PermittedWhileChangingPassword(services.Operation("create-token")))
}

func failedTenTimes(t *testing.T) passwordcredential.PasswordCredential {
	t.Helper()
	credential := credentialChangedAt(t, uservo.NewUserID(uuid.New()), false, admittanceNow)
	for attempt := 0; attempt < passwordcredential.MaxFailedAttempts; attempt++ {
		require.NoError(t, credential.RecordFailure(admittanceNow))
	}
	return credential
}

func TestLoginIsRefusedWhileTheCredentialRefusesAttempts(t *testing.T) {
	credential := failedTenTimes(t)

	assert.Equal(t, services.Refused, services.AdmitLogin(true, credential, admittanceNow.Add(time.Minute)))
	assert.Equal(t, services.Admitted, services.AdmitLogin(true, credential, admittanceNow.Add(passwordcredential.LockDuration)))
}

func TestWhatAlreadyWorksKeepsWorkingWhileTheCredentialRefusesAttempts(t *testing.T) {
	credential := failedTenTimes(t)
	opened := sessionOf(t, credential.UserID(), admittanceNow.Add(time.Second), admittanceNow.Add(time.Hour), credential.ChangedAt())
	issued := tokenOf(t, credential.UserID(), time.Time{})

	assert.Equal(t, services.Admitted, services.AdmitSession(true, admittanceNow.Add(-24*time.Hour), credential, opened, admittanceNow.Add(time.Minute)))
	assert.Equal(t, services.Admitted, services.AdmitToken(true, credential, issued, admittanceNow.Add(time.Minute)))
}
