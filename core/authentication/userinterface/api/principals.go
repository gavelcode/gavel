package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/application/admit"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

type PrincipalResolver struct {
	resolve *admit.Handler
}

func NewPrincipalResolver(resolve *admit.Handler) *PrincipalResolver {
	if resolve == nil {
		panic("authentication/api: admit handler must not be nil")
	}
	return &PrincipalResolver{resolve: resolve}
}

func (r *PrincipalResolver) Resolve(ctx context.Context, sessionCookie, bearerToken string, at time.Time) (auth.Principal, error) {
	query, err := admit.NewCommand(sessionCookie, bearerToken, at)
	if err != nil {
		return auth.Principal{}, fmt.Errorf("build the principal query: %w", err)
	}
	found, err := r.resolve.Execute(ctx, query)
	if errors.Is(err, admit.ErrUnauthenticated) {
		return auth.Principal{}, fmt.Errorf("resolve the principal: %w", auth.ErrUnauthenticated)
	}
	if err != nil {
		return auth.Principal{}, fmt.Errorf("resolve the principal: %w", err)
	}
	return auth.Principal{
		UserID:             found.UserID,
		TenantID:           found.TenantID,
		Email:              found.Email,
		DisplayName:        found.DisplayName,
		Role:               found.Role,
		MustChangePassword: found.MustChangePassword,
		ViaAPIToken:        found.ViaAPIToken,
		APITokenID:         found.APITokenID,
		APITokenEndsAt:     found.APITokenEndsAt,
		Permissions:        found.Permissions,
		WhyNot:             found.WhyNot,
	}, nil
}
