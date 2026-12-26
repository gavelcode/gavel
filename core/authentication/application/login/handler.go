package login

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	orgrepos "github.com/usegavel/gavel/core/organization/domain/repositories"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	tenants  orgrepos.TenantRepository
	users    orgrepos.UserRepository
	sessions authrepos.SessionRepository
	hasher   services.PasswordHasher
	secrets  services.SecretGenerator
}

func NewHandler(tenants orgrepos.TenantRepository, users orgrepos.UserRepository, sessions authrepos.SessionRepository, hasher services.PasswordHasher, secrets services.SecretGenerator) *Handler {
	if tenants == nil {
		panic("authentication/login: tenants repository must not be nil")
	}
	if users == nil {
		panic("authentication/login: users repository must not be nil")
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
	return &Handler{tenants: tenants, users: users, sessions: sessions, hasher: hasher, secrets: secrets}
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

	ok, err := h.hasher.Verify(cmd.PlainPassword(), foundUser.PasswordHash())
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
	sess, err := session.NewSession(sessionToken, foundUser.ID(), sessionvo.NewUserAgent(cmd.UserAgent()), sessionvo.NewIPAddress(cmd.IPAddress()), cmd.OccurredAt(), expiresAt)
	if err != nil {
		return Result{}, fmt.Errorf("new session: %w", err)
	}

	events := sess.Events()
	sess.ClearEvents()

	if err := h.sessions.Save(ctx, sess); err != nil {
		return Result{}, fmt.Errorf("save session: %w", err)
	}

	if err := foundUser.TouchLogin(cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("touch login: %w", err)
	}
	if err := h.users.Save(ctx, foundUser); err != nil {
		return Result{}, fmt.Errorf("save user: %w", err)
	}

	return Result{
		UserID:             foundUser.ID().String(),
		TenantID:           foundTenant.ID().String(),
		Email:              foundUser.Email().String(),
		DisplayName:        foundUser.DisplayName(),
		Role:               foundUser.Role().String(),
		MustChangePassword: foundUser.MustChangePassword(),
		SessionToken:       sessionToken.String(),
		SessionExpiresAt:   expiresAt,
		Events:             event.EventsFromDomain(events),
	}, nil
}
