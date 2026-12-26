package login

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

var decoyPassword = func() password.Password {
	decoy, err := password.NewPassword("a password nobody has")
	if err != nil {
		panic(err)
	}
	return decoy
}()

type Handler struct {
	members     members.Members
	credentials authrepos.PasswordCredentialRepository
	sessions    authrepos.SessionRepository
	hasher      services.PasswordHasher
	secrets     services.SecretGenerator
	decoy       password.PasswordHash
}

func NewHandler(
	m members.Members, credentials authrepos.PasswordCredentialRepository, sessions authrepos.SessionRepository,
	hasher services.PasswordHasher, secrets services.SecretGenerator,
) *Handler {
	if m == nil {
		panic("authentication/login: members must not be nil")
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
	decoy, err := hasher.Hash(context.Background(), decoyPassword)
	if err != nil {
		panic(fmt.Sprintf("authentication/login: prepare the hash that stands in for a missing one: %v", err))
	}
	return &Handler{members: m, credentials: credentials, sessions: sessions, hasher: hasher, secrets: secrets, decoy: decoy}
}

func (h *Handler) refuse(ctx context.Context, cmd Command) (Result, error) {
	if _, err := h.hasher.Verify(ctx, cmd.PlainPassword(), h.decoy); err != nil {
		return Result{}, fmt.Errorf("spend the time of a check: %w", err)
	}
	return Result{}, ErrInvalidCredentials
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	slug, err := tenantvo.NewSlug(cmd.TenantSlug())
	if err != nil {
		return h.refuse(ctx, cmd)
	}
	email, err := uservo.NewEmail(cmd.Email())
	if err != nil {
		return h.refuse(ctx, cmd)
	}

	member, err := h.members.BySlugAndEmail(ctx, slug, email)
	if errors.Is(err, members.ErrTenantNotFound) || errors.Is(err, members.ErrMemberNotFound) {
		return h.refuse(ctx, cmd)
	}
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}

	credential, err := h.credentials.ByUserID(ctx, member.UserID)
	if errors.Is(err, passwordcredential.ErrNotFound) {
		return h.refuse(ctx, cmd)
	}
	if err != nil {
		return Result{}, fmt.Errorf("find password credential: %w", err)
	}
	verdict := services.AdmitLogin(member.Admitted, credential, cmd.OccurredAt())
	if verdict == services.Refused {
		return h.refuse(ctx, cmd)
	}

	if err := credential.RecordAttempt(cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("record the attempt: %w", err)
	}
	if err := h.credentials.Save(ctx, credential); err != nil {
		if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
			return h.refuse(ctx, cmd)
		}
		return Result{}, fmt.Errorf("save the attempt: %w", err)
	}
	credential, err = h.credentials.ByUserID(ctx, member.UserID)
	if err != nil {
		return Result{}, fmt.Errorf("read the password credential again: %w", err)
	}

	ok, err := h.hasher.Verify(ctx, cmd.PlainPassword(), credential.Hash())
	if err != nil {
		return Result{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return Result{}, ErrInvalidCredentials
	}
	credential.ClearAttempts()
	if err := h.credentials.Save(ctx, credential); err != nil {
		if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
			return Result{}, ErrInvalidCredentials
		}
		return Result{}, fmt.Errorf("clear the attempts: %w", err)
	}

	sessionToken, err := h.secrets.NewSessionToken()
	if err != nil {
		return Result{}, fmt.Errorf("generate session token: %w", err)
	}

	expiresAt := cmd.OccurredAt().Add(cmd.SessionTTL())
	sess, err := session.NewSession(sessionToken, member.UserID, cmd.OccurredAt(), expiresAt)
	if err != nil {
		return Result{}, fmt.Errorf("new session: %w", err)
	}

	events := sess.Events()
	sess.ClearEvents()

	if err := h.sessions.Save(ctx, sess); err != nil {
		return Result{}, fmt.Errorf("save session: %w", err)
	}

	return Result{
		UserID:             member.UserID.String(),
		TenantID:           member.TenantID.String(),
		Email:              member.Email.String(),
		DisplayName:        member.DisplayName,
		Role:               member.Role.String(),
		MustChangePassword: verdict == services.ChangePasswordOnly,
		SessionToken:       sessionToken.Reveal(),
		SessionExpiresAt:   expiresAt,
		Events:             event.EventsFromDomain(events),
	}, nil
}
