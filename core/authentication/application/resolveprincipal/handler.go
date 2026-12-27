package resolveprincipal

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
		panic("authentication/resolveprincipal: members must not be nil")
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
	if logger == nil {
		panic("authentication/resolveprincipal: logger must not be nil")
	}
	return &Handler{members: organization, credentials: credentials, sessions: sessions, tokens: tokens, logger: logger}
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

	token, err := h.tokens.ByTokenHash(ctx, apitokenvo.HashSecret(secret))
	if errors.Is(err, apitoken.ErrNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("find token: %w", err)
	}

	member, credential, err := h.memberAndCredential(ctx, token.UserID())
	if err != nil {
		return Principal{}, err
	}
	verdict := services.AdmitToken(member.Admitted, credential, token, query.OccurredAt())
	if verdict == services.Refused {
		return Principal{}, ErrUnauthenticated
	}

	recorded, err := token.RecordUse(query.OccurredAt())
	if err != nil {
		return Principal{}, fmt.Errorf("record the use of the token: %w", err)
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

func (h *Handler) resolveCookie(ctx context.Context, query Query) (Principal, error) {
	cookie, err := sessionvo.NewToken(query.SessionCookie())
	if err != nil {
		return Principal{}, ErrUnauthenticated
	}

	opened, err := h.sessions.ByTokenHash(ctx, sessionvo.HashToken(cookie))
	if errors.Is(err, session.ErrNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("find session: %w", err)
	}

	member, credential, err := h.memberAndCredential(ctx, opened.UserID())
	if err != nil {
		return Principal{}, err
	}
	verdict := services.AdmitSession(member.Admitted, member.ActiveSince, credential, opened, query.OccurredAt())
	if verdict == services.Refused {
		return Principal{}, ErrUnauthenticated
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

func principalOf(member members.Member, verdict services.Verdict) Principal {
	return Principal{
		UserID:             member.UserID.String(),
		TenantID:           member.TenantID.String(),
		Email:              member.Email.String(),
		DisplayName:        member.DisplayName,
		Role:               member.Role.String(),
		MustChangePassword: verdict == services.ChangePasswordOnly,
		Permissions:        member.Role.Permissions().Strings(),
	}
}
