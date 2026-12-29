package admit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/session"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	sessionvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	members     members.Members
	credentials authrepos.PasswordCredentialRepository
	sessions    authrepos.SessionRepository
	tokens      authrepos.APITokenRepository
	logger      *slog.Logger
}

func NewHandler(
	organization members.Members, credentials authrepos.PasswordCredentialRepository,
	sessions authrepos.SessionRepository, tokens authrepos.APITokenRepository, logger *slog.Logger,
) *Handler {
	if organization == nil {
		panic("authentication/admit: members must not be nil")
	}
	if credentials == nil {
		panic("authentication/admit: password credentials repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/admit: sessions repository must not be nil")
	}
	if tokens == nil {
		panic("authentication/admit: tokens repository must not be nil")
	}
	if logger == nil {
		panic("authentication/admit: logger must not be nil")
	}
	return &Handler{members: organization, credentials: credentials, sessions: sessions, tokens: tokens, logger: logger}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.BearerToken() != "" {
		return h.resolveBearer(ctx, cmd)
	}
	if cmd.SessionCookie() != "" {
		return h.resolveCookie(ctx, cmd)
	}
	return Result{}, ErrUnauthenticated
}

func (h *Handler) resolveBearer(ctx context.Context, cmd Command) (Result, error) {
	secret, err := apitokenvo.NewSecret(cmd.BearerToken())
	if err != nil {
		return Result{}, ErrUnauthenticated
	}

	token, err := h.tokens.ByTokenHash(ctx, apitokenvo.HashSecret(secret))
	if errors.Is(err, apitoken.ErrNotFound) {
		return Result{}, ErrUnauthenticated
	}
	if err != nil {
		return Result{}, fmt.Errorf("find token: %w", err)
	}

	member, credential, err := h.memberAndCredential(ctx, token.UserID())
	if err != nil {
		return Result{}, err
	}
	verdict := services.AdmitToken(member.Admitted, credential.Origin(), token.Validity(), cmd.OccurredAt())
	if verdict == services.Refused {
		return Result{}, ErrUnauthenticated
	}

	recorded, err := token.RecordUse(cmd.OccurredAt())
	if err != nil {
		return Result{}, fmt.Errorf("record the use of the token: %w", err)
	}
	if recorded {
		if err := h.tokens.Save(ctx, token); err != nil && !errors.Is(err, apitoken.ErrConcurrentUpdate) {
			h.logger.WarnContext(ctx, "could not note the last use of an admitted token",
				"token_id", token.ID().String(), "error", err)
		}
	}
	principal := principalOf(member, verdict)
	principal.ViaAPIToken = true
	principal.APITokenID = token.ID().String()
	principal.APITokenEndsAt = token.ExpiresAt()
	permitted := token.Scopes().Permit(member.Role)
	principal.Permissions = permitted.Strings()
	principal.WhyNot = map[string]string{}
	for _, permission := range uservo.AllPermissions() {
		if !permitted.Contains(permission) {
			principal.WhyNot[permission.String()] = token.Scopes().WhyNot(permission)
		}
	}
	return principal, nil
}

func (h *Handler) resolveCookie(ctx context.Context, cmd Command) (Result, error) {
	cookie, err := sessionvo.NewToken(cmd.SessionCookie())
	if err != nil {
		return Result{}, ErrUnauthenticated
	}

	opened, err := h.sessions.ByTokenHash(ctx, sessionvo.HashToken(cookie))
	if errors.Is(err, session.ErrNotFound) {
		return Result{}, ErrUnauthenticated
	}
	if err != nil {
		return Result{}, fmt.Errorf("find session: %w", err)
	}

	member, credential, err := h.memberAndCredential(ctx, opened.UserID())
	if err != nil {
		return Result{}, err
	}
	verdict := services.AdmitSession(member.Admitted, member.ActiveSince, credential, opened, cmd.OccurredAt())
	if verdict == services.Refused {
		return Result{}, ErrUnauthenticated
	}
	return principalOf(member, verdict), nil
}

func (h *Handler) memberAndCredential(ctx context.Context, userID uservo.UserID) (members.Member, passwordcredential.PasswordCredential, error) {
	member, err := h.members.ByID(ctx, userID)
	if errors.Is(err, members.ErrMemberNotFound) {
		return members.Member{}, passwordcredential.PasswordCredential{}, ErrUnauthenticated
	}
	if err != nil {
		return members.Member{}, passwordcredential.PasswordCredential{}, fmt.Errorf("find member: %w", err)
	}
	credential, err := h.credentials.ByUserID(ctx, userID)
	if errors.Is(err, passwordcredential.ErrNotFound) {
		return members.Member{}, passwordcredential.PasswordCredential{}, ErrUnauthenticated
	}
	if err != nil {
		return members.Member{}, passwordcredential.PasswordCredential{}, fmt.Errorf("find password credential: %w", err)
	}
	return member, credential, nil
}

func principalOf(member members.Member, verdict services.Verdict) Result {
	return Result{
		UserID:             member.UserID.String(),
		TenantID:           member.TenantID.String(),
		Email:              member.Email.String(),
		DisplayName:        member.DisplayName.String(),
		Role:               member.Role.String(),
		MustChangePassword: verdict == services.ChangePasswordOnly,
		Permissions:        member.Role.Permissions().Strings(),
	}
}
