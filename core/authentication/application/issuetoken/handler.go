package issuetoken

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	members     members.Members
	credentials authrepos.PasswordCredentialRepository
	tokens      authrepos.APITokenRepository
	secrets     services.SecretGenerator
}

func NewHandler(
	m members.Members, credentials authrepos.PasswordCredentialRepository,
	tokens authrepos.APITokenRepository, secrets services.SecretGenerator,
) *Handler {
	if m == nil {
		panic("authentication/issuetoken: members must not be nil")
	}
	if credentials == nil {
		panic("authentication/issuetoken: password credentials repository must not be nil")
	}
	if tokens == nil {
		panic("authentication/issuetoken: tokens repository must not be nil")
	}
	if secrets == nil {
		panic("authentication/issuetoken: secret generator must not be nil")
	}
	return &Handler{members: m, credentials: credentials, tokens: tokens, secrets: secrets}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	scopes, err := parseScopes(cmd.Scopes())
	if err != nil {
		return Result{}, err
	}
	member, err := h.members.ByID(ctx, cmd.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}
	credential, err := h.credentials.ByUserID(ctx, cmd.UserID())
	if err != nil {
		return Result{}, fmt.Errorf("find password credential: %w", err)
	}
	switch services.AdmitIssuingToken(member.Admitted, credential) {
	case services.Refused:
		return Result{}, fmt.Errorf("%w: cannot issue token for a member who is not admitted", apitokenvo.ErrInvalid)
	case services.ChangePasswordOnly:
		return Result{}, ErrPasswordMustChange
	case services.Admitted:
	}

	for _, scope := range scopes {
		if !scope.GrantableTo(member.Role) {
			return Result{}, fmt.Errorf("%w: scope %s, role %s", apitokenvo.ErrScopeNotGrantable, scope.String(), member.Role.String())
		}
	}

	secret, err := h.secrets.NewAPITokenSecret()
	if err != nil {
		return Result{}, fmt.Errorf("generate api token secret: %w", err)
	}

	tokenName, err := apitokenvo.NewName(cmd.Name())
	if err != nil {
		return Result{}, fmt.Errorf("new api token: %w", err)
	}
	token, err := apitoken.NewAPIToken(secret, member.TenantID, member.UserID, tokenName, scopes, cmd.OccurredAt(), cmd.ExpiresAt())
	if err != nil {
		return Result{}, fmt.Errorf("new api token: %w", err)
	}

	events := token.Events()
	token.ClearEvents()

	if err := h.tokens.Save(ctx, token); err != nil {
		return Result{}, fmt.Errorf("save api token: %w", err)
	}

	tokenScopes := token.Scopes()
	scopeStrings := make([]string, 0, len(tokenScopes))
	for _, s := range tokenScopes {
		scopeStrings = append(scopeStrings, s.String())
	}

	return Result{
		TokenID:     token.ID().String(),
		UserID:      token.UserID().String(),
		TenantID:    token.TenantID().String(),
		Name:        token.Name(),
		TokenPrefix: token.TokenPrefix(),
		Scopes:      scopeStrings,
		PlainSecret: secret.Reveal(),
		Events:      event.EventsFromDomain(events),
	}, nil
}

func parseScopes(raw []string) (apitokenvo.Scopes, error) {
	out := make(apitokenvo.Scopes, 0, len(raw))
	for _, r := range raw {
		s, err := apitokenvo.NewScope(r)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
