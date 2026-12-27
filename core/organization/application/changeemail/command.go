package changeemail

import (
	"fmt"
	"strings"
	"time"

	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Command struct {
	tenantSlug tenantvo.Slug
	current    uservo.Email
	next       uservo.Email
	occurredAt time.Time
}

func NewCommand(tenantSlug, current, next string, occurredAt time.Time) (Command, error) {
	slug, err := tenantvo.NewSlug(tenantSlug)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(current) == "" {
		return Command{}, fmt.Errorf("%w: the current email must not be empty", ErrInvalidCommand)
	}
	stored, err := uservo.ReconstituteEmail(current)
	if err != nil {
		return Command{}, fmt.Errorf("%w: current email: %w", ErrInvalidCommand, err)
	}
	chosen, err := uservo.NewEmail(next)
	if err != nil {
		return Command{}, fmt.Errorf("%w: new email: %w", ErrInvalidCommand, err)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{tenantSlug: slug, current: stored, next: chosen, occurredAt: occurredAt}, nil
}

func (c Command) TenantSlug() tenantvo.Slug { return c.tenantSlug }
func (c Command) Current() uservo.Email     { return c.current }
func (c Command) Next() uservo.Email        { return c.next }
func (c Command) OccurredAt() time.Time     { return c.occurredAt }
