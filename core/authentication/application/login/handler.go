package login

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/passwordcheck"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/application/event"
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
	checker     *passwordcheck.Checker
}

func NewHandler(
	ctx context.Context, organization members.Members, credentials authrepos.PasswordCredentialRepository, sessions authrepos.SessionRepository,
	hasher services.PasswordHasher, secrets services.SecretGenerator, now func() time.Time,
) *Handler {
	if organization == nil {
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
	decoy, err := hasher.Hash(ctx, decoyPassword)
	if err != nil {
		panic(fmt.Sprintf("authentication/login: prepare the hash that stands in for a missing one: %v", err))
	}
	return &Handler{members: organization, credentials: credentials, sessions: sessions, hasher: hasher, secrets: secrets, decoy: decoy, checker: passwordcheck.NewChecker(credentials, hasher, now)}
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

	checked, err := h.checker.Check(ctx, member.UserID, cmd.PlainPassword())
	if err != nil {
		return Result{}, fmt.Errorf("check the password: %w", err)
	}
	switch checked.Result() {
	case passwordcheck.AttemptsRefused:
		if checked.Verified() {
			return Result{}, ErrInvalidCredentials
		}
		return h.refuse(ctx, cmd)
	case passwordcheck.WrongPassword:
		return Result{}, ErrInvalidCredentials
	case passwordcheck.RightPassword:
	}
	verified := checked.Credential()
	verdict = services.AdmitLogin(member.Admitted, verified, cmd.OccurredAt())
	if verdict == services.Refused {
		return Result{}, ErrInvalidCredentials
	}

	sessionToken, err := h.secrets.NewSessionToken()
	if err != nil {
		return Result{}, fmt.Errorf("generate session token: %w", err)
	}

	expiresAt := cmd.OccurredAt().Add(cmd.SessionTTL())
	sess, err := session.NewSession(sessionToken, member.UserID, cmd.OccurredAt(), expiresAt, verified.ChangedAt())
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
		DisplayName:        member.DisplayName.String(),
		Role:               member.Role.String(),
		Permissions:        member.Role.Permissions().Strings(),
		MustChangePassword: verdict == services.ChangePasswordOnly,
		SessionToken:       sessionToken.Reveal(),
		SessionExpiresAt:   expiresAt,
		Events:             event.EventsFromDomain(events),
	}, nil
}
