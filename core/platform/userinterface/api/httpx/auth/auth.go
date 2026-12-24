package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

type PrincipalResolver interface {
	Resolve(ctx context.Context, sessionCookie, bearerToken string, at time.Time) (Principal, error)
}

type Middleware struct {
	Resolve PrincipalResolver
	Cookie  SessionCookie
	Now     Clock
}

func NewMiddleware(resolve PrincipalResolver, cookie SessionCookie, now Clock) *Middleware {
	if resolve == nil {
		panic("middleware/auth: principal resolver must not be nil")
	}
	if now == nil {
		now = time.Now
	}
	return &Middleware{Resolve: resolve, Cookie: cookie, Now: now}
}

func (m *Middleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		principal, err := m.resolve(request)
		if err != nil {
			httpx.WriteProblem(writer, http.StatusUnauthorized, "unauthenticated")
			return
		}
		ctx := WithPrincipal(request.Context(), principal)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

func (m *Middleware) RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			principal, ok := PrincipalFromContext(request.Context())
			if !ok {
				httpx.WriteProblem(writer, http.StatusUnauthorized, "unauthenticated")
				return
			}
			if !slices.Contains(roles, principal.Role) {
				httpx.WriteProblem(writer, http.StatusForbidden, "insufficient role")
				return
			}
			next.ServeHTTP(writer, request)
		})
	}
}

func (m *Middleware) RequireScopeOrRole(scope, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			principal, ok := PrincipalFromContext(request.Context())
			if !ok {
				httpx.WriteProblem(writer, http.StatusUnauthorized, "unauthenticated")
				return
			}
			if principal.ViaAPIToken {
				if !slices.Contains(principal.Scopes, scope) {
					httpx.WriteProblem(writer, http.StatusForbidden, "missing scope: "+scope)
					return
				}
			} else {
				if principal.Role != role {
					httpx.WriteProblem(writer, http.StatusForbidden, "requires role: "+role)
					return
				}
			}
			next.ServeHTTP(writer, request)
		})
	}
}

func (m *Middleware) RequireScope(scope string) func(http.Handler) http.Handler {
	return m.RequireAnyScope(scope)
}

func (m *Middleware) RequireAnyScope(scopes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			principal, ok := PrincipalFromContext(request.Context())
			if !ok {
				httpx.WriteProblem(writer, http.StatusUnauthorized, "unauthenticated")
				return
			}
			if principal.ViaAPIToken && !holdsAny(principal.Scopes, scopes) {
				httpx.WriteProblem(writer, http.StatusForbidden, "missing scope: "+strings.Join(scopes, " or "))
				return
			}
			next.ServeHTTP(writer, request)
		})
	}
}

func holdsAny(held, wanted []string) bool {
	return slices.ContainsFunc(wanted, func(scope string) bool { return slices.Contains(held, scope) })
}

func (m *Middleware) resolve(request *http.Request) (*Principal, error) {
	bearer := extractBearer(request.Header.Get("Authorization"))
	cookie := m.Cookie.Read(request)
	if bearer == "" && cookie == "" {
		return nil, errors.New("no credentials")
	}

	principal, err := m.Resolve.Resolve(request.Context(), cookie, bearer, m.Now())
	if err != nil {
		return nil, err
	}
	return &principal, nil
}

func extractBearer(authz string) string {
	const prefix = "Bearer "
	if !strings.HasPrefix(authz, prefix) {
		return ""
	}
	return strings.TrimSpace(authz[len(prefix):])
}
