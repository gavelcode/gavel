package issuetoken

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var internalTestTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func TestNewHandlerPanicsOnNilUsers(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(nil, &stubCredentials{}, &stubTokenRepo{}, &stubSecrets{})
	})
}

func TestNewHandlerPanicsOnNilCredentials(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubMembers{}, nil, &stubTokenRepo{}, &stubSecrets{})
	})
}

func TestNewHandlerPanicsOnNilTokens(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubMembers{}, &stubCredentials{}, nil, &stubSecrets{})
	})
}

func TestNewHandlerPanicsOnNilSecrets(t *testing.T) {
	assert.Panics(t, func() {
		NewHandler(&stubMembers{}, &stubCredentials{}, &stubTokenRepo{}, nil)
	})
}

func TestExecuteReturnsErrorOnInvalidScope(t *testing.T) {
	foundUser := seedInternalUser(t)
	handler := NewHandler(&stubMembers{member: memberOf(t, foundUser)}, &stubCredentials{}, &stubTokenRepo{}, &stubSecrets{})
	cmd := Command{userID: foundUser.ID(), name: "ci", scopes: []string{"nuke"}, occurredAt: internalTestTime, asker: internalAsker()}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.ErrorIs(t, err, apitokenvo.ErrInvalid)
}

func TestExecuteReturnsErrorOnSecretGeneratorFailure(t *testing.T) {
	foundUser := seedInternalUser(t)
	secrets := &stubSecrets{err: errors.New("entropy depleted")}
	handler := NewHandler(&stubMembers{member: memberOf(t, foundUser)}, &stubCredentials{}, &stubTokenRepo{}, secrets)

	cmd := Command{userID: foundUser.ID(), name: "ci", scopes: []string{"read"}, occurredAt: internalTestTime, asker: internalAsker()}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "generate api token secret")
}

func TestExecuteReturnsErrorOnARandomTextThatMakesNoSecret(t *testing.T) {
	foundUser := seedInternalUser(t)
	secrets := &stubSecrets{random: "short"}
	handler := NewHandler(&stubMembers{member: memberOf(t, foundUser)}, &stubCredentials{}, &stubTokenRepo{}, secrets)

	cmd := Command{userID: foundUser.ID(), name: "ci", scopes: []string{"read"}, occurredAt: internalTestTime, asker: internalAsker()}
	_, err := handler.Execute(context.Background(), cmd)
	require.ErrorIs(t, err, apitokenvo.ErrInvalid)
	assert.Contains(t, err.Error(), "build api token secret")
}

func TestExecuteReturnsErrorOnNewAPITokenDomainFailure(t *testing.T) {
	foundUser := seedInternalUser(t)
	secrets := &stubSecrets{random: randomForSecret}
	handler := NewHandler(&stubMembers{member: memberOf(t, foundUser)}, &stubCredentials{}, &stubTokenRepo{}, secrets)

	cmd := Command{userID: foundUser.ID(), name: "", scopes: []string{"read"}, occurredAt: internalTestTime, asker: internalAsker()}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "new api token")
}

func TestExecuteReturnsErrorOnTokenSaveFailure(t *testing.T) {
	foundUser := seedInternalUser(t)
	secrets := &stubSecrets{random: randomForSecret}
	tokenRepo := &stubTokenRepo{saveErr: errors.New("save broken")}
	handler := NewHandler(&stubMembers{member: memberOf(t, foundUser)}, &stubCredentials{}, tokenRepo, secrets)

	cmd := Command{userID: foundUser.ID(), name: "ci", scopes: []string{"read"}, occurredAt: internalTestTime, duration: apitokenvo.NoDuration(), asker: internalAsker()}
	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "save api token")
}

func seedInternalUser(t *testing.T) user.User {
	t.Helper()
	tenantID := tenant.NewTenantID(uuid.New())
	email := organizationtest.UserEmail(t, "alice@example.com")
	foundUser, err := user.NewUser(tenantID, email, organizationtest.UserDisplayName(t, "Alice"), uservo.RoleAdmin, internalTestTime)
	require.NoError(t, err)
	foundUser.ClearEvents()
	return foundUser
}

func memberOf(t *testing.T, found user.User) members.Member {
	t.Helper()
	name, err := uservo.ReconstituteDisplayName(found.DisplayName())
	require.NoError(t, err)
	return members.Member{
		UserID: found.ID(), TenantID: found.TenantID(), Email: found.Email(),
		DisplayName: name, Role: found.Role(), Admitted: true,
	}
}

type stubMembers struct {
	members.Members
	member members.Member
}

func (s *stubMembers) ByID(_ context.Context, _ uservo.UserID) (members.Member, error) {
	return s.member, nil
}

type stubCredentials struct{}

func (r *stubCredentials) Save(_ context.Context, _ passwordcredential.PasswordCredential) error {
	return nil
}
func (r *stubCredentials) ByUserID(_ context.Context, userID uservo.UserID) (passwordcredential.PasswordCredential, error) {
	hash, err := password.NewPasswordHash("$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g")
	if err != nil {
		return passwordcredential.PasswordCredential{}, fmt.Errorf("stub password hash: %w", err)
	}
	credential, err := passwordcredential.NewChosenPasswordCredential(userID, hash, internalTestTime)
	if err != nil {
		return passwordcredential.PasswordCredential{}, fmt.Errorf("stub password credential: %w", err)
	}
	return credential, nil
}

type stubTokenRepo struct {
	saveErr error
}

func (r *stubTokenRepo) Save(_ context.Context, _ apitoken.APIToken) error { return r.saveErr }
func (r *stubTokenRepo) ByID(_ context.Context, _ apitokenvo.APITokenID) (apitoken.APIToken, error) {
	return apitoken.APIToken{}, nil
}
func (r *stubTokenRepo) ByTokenHash(_ context.Context, _ apitokenvo.SecretHash) (apitoken.APIToken, error) {
	return apitoken.APIToken{}, nil
}

const randomForSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

type stubSecrets struct {
	random string
	err    error
}

func (s *stubSecrets) NewRandomSecret() (string, error)        { return s.random, s.err }
func (s *stubSecrets) NewSessionToken() (session.Token, error) { return session.Token{}, nil }

func internalAsker() Asker {
	asker, err := NewAsker(uservo.RoleAdmin.Permissions().Strings(), time.Time{})
	if err != nil {
		panic(err)
	}
	return asker
}
