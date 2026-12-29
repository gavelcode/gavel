package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

type PrincipalResolver interface {
	Resolve(ctx context.Context, sessionCookie, bearerToken string, at time.Time) (Principal, error)
}

var ErrUnauthenticated = errors.New("unauthenticated")

type PasswordChangeGate interface {
	Permits(operation string) bool
}

type Middleware struct {
	Resolve PrincipalResolver
	Cookie  SessionCookie
	Now     Clock
	Logger  *slog.Logger
	Gate    PasswordChangeGate
}

func NewMiddleware(resolve PrincipalResolver, cookie SessionCookie, now Clock, logger *slog.Logger, gate PasswordChangeGate) *Middleware {
	if resolve == nil {
		panic("middleware/auth: principal resolver must not be nil")
	}
	if logger == nil {
		panic("middleware/auth: logger must not be nil")
	}
	if gate == nil {
		panic("middleware/auth: password change gate must not be nil")
	}
	if now == nil {
		now = time.Now
	}
	return &Middleware{Resolve: resolve, Cookie: cookie, Now: now, Logger: logger, Gate: gate}
}

func (m *Middleware) Authenticate(next http.Handler) http.Handler {
	return m.authenticate("", next)
}

func (m *Middleware) AuthenticateFor(operation string) func(http.Handler) http.Handler {
	if operation == "" {
		panic("middleware/auth: an operation must be named")
	}
	return func(next http.Handler) http.Handler { return m.authenticate(operation, next) }
}

func (m *Middleware) authenticate(operation string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		principal, err := m.resolve(request)
		if errors.Is(err, ErrUnauthenticated) {
			m.refuse(writer, request, http.StatusUnauthorized, "unauthenticated")
			return
		}
		if err != nil {
			httpx.WriteInternal(m.Logger, writer, request, err)
			return
		}
		if principal.MustChangePassword && (operation == "" || !m.Gate.Permits(operation)) {
			m.refuse(writer, request, http.StatusForbidden, passwordMustChangeDetail)
			return
		}
		ctx := WithPrincipal(request.Context(), principal)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

const passwordMustChangeDetail = "the password must be changed before anything else"

type Permission interface {
	String() string
	Words() string
}

func (m *Middleware) Require(permission Permission) func(http.Handler) http.Handler {
	if permission == nil {
		panic("middleware/auth: a permission must be named")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			principal, ok := PrincipalFromContext(request.Context())
			if !ok {
				m.refuse(writer, request, http.StatusUnauthorized, "unauthenticated")
				return
			}
			if !slices.Contains(principal.Permissions, permission.String()) {
				if writeErr := httpx.WriteMissingPermission(writer, refusal(principal, permission)); writeErr != nil {
					httpx.LogUndelivered(m.Logger, request, writeErr)
				}
				return
			}
			next.ServeHTTP(writer, request)
		})
	}
}

func (m *Middleware) refuse(writer http.ResponseWriter, request *http.Request, status int, detail string) {
	if err := httpx.WriteProblem(writer, status, detail); err != nil {
		httpx.LogUndelivered(m.Logger, request, err)
	}
}

func refusal(principal *Principal, permission Permission) string {
	if reason, known := principal.WhyNot[permission.String()]; known && principal.ViaAPIToken {
		return "this token may not " + permission.Words() + ": " + reason
	}
	return "you may not " + permission.Words()
}

func (m *Middleware) resolve(request *http.Request) (*Principal, error) {
	bearer := extractBearer(request.Header.Get("Authorization"))
	cookie := m.Cookie.Read(request)
	if bearer == "" && cookie == "" {
		return nil, ErrUnauthenticated
	}

	principal, err := m.Resolve.Resolve(request.Context(), cookie, bearer, m.Now())
	if err != nil {
		return nil, fmt.Errorf("resolve the principal of the request: %w", err)
	}
	return &principal, nil
}

func extractBearer(authz string) string {
	scheme, token, found := strings.Cut(authz, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}
