package resolveprincipal

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	orgrepos "github.com/usegavel/gavel/core/organization/domain/repositories"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	users       orgrepos.UserRepository
	credentials authrepos.PasswordCredentialRepository
	sessions    authrepos.SessionRepository
	tokens      authrepos.APITokenRepository
}

func NewHandler(users orgrepos.UserRepository, credentials authrepos.PasswordCredentialRepository, sessions authrepos.SessionRepository, tokens authrepos.APITokenRepository) *Handler {
	if users == nil {
		panic("authentication/resolveprincipal: users repository must not be nil")
	}
	if credentials == nil {
		panic("authentication/resolveprincipal: password credentials repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/resolveprincipal: sessions repository must not be nil")
	}
	if tokens == nil {
		panic("authentication/resolveprincipal: tokens repository must not be nil")
	}
	return &Handler{users: users, credentials: credentials, sessions: sessions, tokens: tokens}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Principal, error) {
	if query.BearerToken() != "" {
		return h.resolveBearer(ctx, query)
	}
	if query.SessionCookie() != "" {
		return h.resolveCookie(ctx, query)
	}
	return Principal{}, ErrUnauthenticated
}

func (h *Handler) resolveBearer(ctx context.Context, query Query) (Principal, error) {
	secret, err := apitokenvo.NewSecret(query.BearerToken())
	if err != nil {
		return Principal{}, ErrUnauthenticated
	}
	hash := apitokenvo.HashSecret(secret)

	token, err := h.tokens.ByTokenHash(ctx, hash)
	if err != nil {
		if errors.Is(err, apitoken.ErrNotFound) {
			return Principal{}, ErrUnauthenticated
		}
		return Principal{}, fmt.Errorf("find token: %w", err)
	}
	if token.IsExpired(query.OccurredAt()) {
		return Principal{}, ErrUnauthenticated
	}

	foundUser, err := h.users.ByID(ctx, token.UserID())
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			return Principal{}, ErrUnauthenticated
		}
		return Principal{}, fmt.Errorf("find token user: %w", err)
	}
	if !foundUser.IsActive() {
		return Principal{}, ErrUnauthenticated
	}

	mustChange, err := h.mustChangePassword(ctx, foundUser.ID())
	if err != nil {
		return Principal{}, err
	}
	scopes := token.Scopes().GrantableTo(foundUser.Role()).Effective()
	scopeStrings := make([]string, 0, len(scopes))
	for _, s := range scopes {
		scopeStrings = append(scopeStrings, s.String())
	}

	return Principal{
		UserID:             foundUser.ID().String(),
		TenantID:           foundUser.TenantID().String(),
		Email:              foundUser.Email().String(),
		DisplayName:        foundUser.DisplayName(),
		Role:               foundUser.Role().String(),
		MustChangePassword: mustChange,
		ViaAPIToken:        true,
		APITokenID:         token.ID().String(),
		Scopes:             scopeStrings,
	}, nil
}

func (h *Handler) resolveCookie(ctx context.Context, query Query) (Principal, error) {
	cookie, err := sessionvo.NewToken(query.SessionCookie())
	if err != nil {
		return Principal{}, ErrUnauthenticated
	}
	hash := sessionvo.HashToken(cookie)

	sess, err := h.sessions.ByTokenHash(ctx, hash)
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return Principal{}, ErrUnauthenticated
		}
		return Principal{}, fmt.Errorf("find session: %w", err)
	}
	if sess.IsExpired(query.OccurredAt()) {
		return Principal{}, ErrUnauthenticated
	}

	foundUser, err := h.users.ByID(ctx, sess.UserID())
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			return Principal{}, ErrUnauthenticated
		}
		return Principal{}, fmt.Errorf("find session user: %w", err)
	}
	if !foundUser.IsActive() {
		return Principal{}, ErrUnauthenticated
	}

	mustChange, err := h.mustChangePassword(ctx, foundUser.ID())
	if err != nil {
		return Principal{}, err
	}
	return Principal{
		UserID:             foundUser.ID().String(),
		TenantID:           foundUser.TenantID().String(),
		Email:              foundUser.Email().String(),
		DisplayName:        foundUser.DisplayName(),
		Role:               foundUser.Role().String(),
		MustChangePassword: mustChange,
		ViaAPIToken:        false,
	}, nil
}

func (h *Handler) mustChangePassword(ctx context.Context, userID uservo.UserID) (bool, error) {
	credential, err := h.credentials.ByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, passwordcredential.ErrNotFound) {
			return false, ErrUnauthenticated
		}
		return false, fmt.Errorf("find password credential: %w", err)
	}
	return credential.MustChange(), nil
}
