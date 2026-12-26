package login

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	orgrepos "github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	tenants     orgrepos.TenantRepository
	users       orgrepos.UserRepository
	credentials authrepos.PasswordCredentialRepository
	sessions    authrepos.SessionRepository
	hasher      services.PasswordHasher
	secrets     services.SecretGenerator
}

func NewHandler(tenants orgrepos.TenantRepository, users orgrepos.UserRepository, credentials authrepos.PasswordCredentialRepository, sessions authrepos.SessionRepository, hasher services.PasswordHasher, secrets services.SecretGenerator) *Handler {
	if tenants == nil {
		panic("authentication/login: tenants repository must not be nil")
	}
	if users == nil {
		panic("authentication/login: users repository must not be nil")
	}
	if credentials == nil {
		panic("authentication/login: password credentials repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/login: sessions repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/login: password hasher must not be nil")
	}
	if secrets == nil {
		panic("authentication/login: secret generator must not be nil")
	}
	return &Handler{tenants: tenants, users: users, credentials: credentials, sessions: sessions, hasher: hasher, secrets: secrets}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.TenantSlug())
	if err != nil {
		return Result{}, ErrInvalidCredentials
	}
	email, err := uservo.NewEmail(cmd.Email())
	if err != nil {
		return Result{}, ErrInvalidCredentials
	}

	foundTenant, err := h.tenants.BySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, tenant.ErrTenantNotFound) {
			return Result{}, ErrInvalidCredentials
		}
		return Result{}, fmt.Errorf("find tenant: %w", err)
	}
	if !foundTenant.Status().IsActive() {
		return Result{}, ErrInvalidCredentials
	}

	foundUser, err := h.users.ByEmail(ctx, foundTenant.ID(), email)
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			return Result{}, ErrInvalidCredentials
		}
		return Result{}, fmt.Errorf("find user: %w", err)
	}
	if !foundUser.IsActive() {
		return Result{}, ErrInvalidCredentials
	}

	credential, err := h.credentials.ByUserID(ctx, foundUser.ID())
	if err != nil {
		if errors.Is(err, passwordcredential.ErrNotFound) {
			return Result{}, ErrInvalidCredentials
		}
		return Result{}, fmt.Errorf("find password credential: %w", err)
	}
	ok, err := h.hasher.Verify(cmd.PlainPassword(), credential.Hash())
	if err != nil {
		return Result{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return Result{}, ErrInvalidCredentials
	}

	sessionToken, err := h.secrets.NewSessionToken()
	if err != nil {
		return Result{}, fmt.Errorf("generate session token: %w", err)
	}

	expiresAt := cmd.OccurredAt().Add(cmd.SessionTTL())
	sess, err := session.NewSession(sessionToken, foundUser.ID(), cmd.OccurredAt(), expiresAt)
	if err != nil {
		return Result{}, fmt.Errorf("new session: %w", err)
	}

	events := sess.Events()
	sess.ClearEvents()

	if err := h.sessions.Save(ctx, sess); err != nil {
		return Result{}, fmt.Errorf("save session: %w", err)
	}

	return Result{
		UserID:             foundUser.ID().String(),
		TenantID:           foundTenant.ID().String(),
		Email:              foundUser.Email().String(),
		DisplayName:        foundUser.DisplayName(),
		Role:               foundUser.Role().String(),
		MustChangePassword: credential.MustChange(),
		SessionToken:       sessionToken.Reveal(),
		SessionExpiresAt:   expiresAt,
		Events:             event.EventsFromDomain(events),
	}, nil
}
