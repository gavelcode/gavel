package issuetoken

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	authrepos "github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	orgrepos "github.com/usegavel/gavel/core/organization/domain/repositories"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	users   orgrepos.UserRepository
	tokens  authrepos.APITokenRepository
	secrets services.SecretGenerator
}

func NewHandler(users orgrepos.UserRepository, tokens authrepos.APITokenRepository, secrets services.SecretGenerator) *Handler {
	if users == nil {
		panic("authentication/issuetoken: users repository must not be nil")
	}
	if tokens == nil {
		panic("authentication/issuetoken: tokens repository must not be nil")
	}
	if secrets == nil {
		panic("authentication/issuetoken: secret generator must not be nil")
	}
	return &Handler{users: users, tokens: tokens, secrets: secrets}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	userID := cmd.UserID()
	scopes, err := parseScopes(cmd.Scopes())
	if err != nil {
		return Result{}, err
	}
	foundUser, err := h.users.ByID(ctx, userID)
	if err != nil {
		return Result{}, fmt.Errorf("find user: %w", err)
	}
	if !foundUser.IsActive() {
		return Result{}, fmt.Errorf("%w: cannot issue token for inactive user", apitokenvo.ErrInvalid)
	}

	for _, scope := range scopes {
		if !scope.GrantableTo(foundUser.Role()) {
			return Result{}, fmt.Errorf("%w: scope %s, role %s", apitokenvo.ErrScopeNotGrantable, scope.String(), foundUser.Role().String())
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
	token, err := apitoken.NewAPIToken(secret, foundUser.TenantID(), foundUser.ID(), tokenName, scopes, cmd.OccurredAt(), cmd.ExpiresAt())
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
		PlainSecret: secret.String(),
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
