package activate

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Command struct {
	slug       tenant.Slug
	occurredAt time.Time
}

func NewCommand(tenantSlug string, occurredAt time.Time) (Command, error) {
	if strings.TrimSpace(tenantSlug) == "" {
		return Command{}, fmt.Errorf("%w: tenantSlug must not be empty", ErrInvalidCommand)
	}
	slug, err := tenant.NewSlug(tenantSlug)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant slug: %w", ErrInvalidCommand, err)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{slug: slug, occurredAt: occurredAt}, nil
}

func (c Command) Slug() tenant.Slug     { return c.slug }
func (c Command) OccurredAt() time.Time { return c.occurredAt }
