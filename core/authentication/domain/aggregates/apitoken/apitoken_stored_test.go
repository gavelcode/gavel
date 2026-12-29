package apitoken_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestReconstituteAPITokenRefusesWhatANewTokenCouldNotBe(t *testing.T) {
	identity := apitokenvo.NewAPITokenID(uuid.New())
	hash, err := apitokenvo.NewSecretHash(validAPITokenHash)
	require.NoError(t, err)
	scopes := apitokenvo.Scopes{apitokenvo.ScopeIngest}
	tests := map[string]func() (apitoken.APIToken, error){
		"id": func() (apitoken.APIToken, error) {
			return apitoken.ReconstituteAPIToken(apitokenvo.APITokenID{}, mustTenantID(t), mustUserID(t), "bot", hash, "gav_AAAAAAAA", scopes, authTestTime, time.Time{}, time.Time{}, false, 1)
		},
		"secret hash": func() (apitoken.APIToken, error) {
			return apitoken.ReconstituteAPIToken(identity, mustTenantID(t), mustUserID(t), "bot", apitokenvo.SecretHash{}, "gav_AAAAAAAA", scopes, authTestTime, time.Time{}, time.Time{}, false, 1)
		},
		"tenant": func() (apitoken.APIToken, error) {
			return apitoken.ReconstituteAPIToken(identity, tenant.TenantID{}, mustUserID(t), "bot", hash, "gav_AAAAAAAA", scopes, authTestTime, time.Time{}, time.Time{}, false, 1)
		},
		"user": func() (apitoken.APIToken, error) {
			return apitoken.ReconstituteAPIToken(identity, mustTenantID(t), user.UserID{}, "bot", hash, "gav_AAAAAAAA", scopes, authTestTime, time.Time{}, time.Time{}, false, 1)
		},
	}
	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := build()
			require.ErrorIs(t, err, apitokenvo.ErrInvalid)
		})
	}
}
