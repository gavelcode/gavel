package setpassword

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
)

type Command struct {
	tenantSlug   string
	email        string
	temporary    password.Password
	revokeTokens bool
	occurredAt   time.Time
}

func NewCommand(tenantSlug, email, temporaryPassword string, revokeTokens bool, occurredAt time.Time) (Command, error) {
	chosen, err := password.NewPassword(temporaryPassword)
	if err != nil {
		return Command{}, fmt.Errorf("%w: password: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(tenantSlug) == "" {
		return Command{}, fmt.Errorf("%w: tenantSlug must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(email) == "" {
		return Command{}, fmt.Errorf("%w: email must not be empty", ErrInvalidCommand)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{tenantSlug: tenantSlug, email: email, temporary: chosen, revokeTokens: revokeTokens, occurredAt: occurredAt}, nil
}

func (c Command) TenantSlug() string           { return c.tenantSlug }
func (c Command) Email() string                { return c.email }
func (c Command) Temporary() password.Password { return c.temporary }
func (c Command) RevokeTokens() bool           { return c.revokeTokens }
func (c Command) OccurredAt() time.Time        { return c.occurredAt }
