package admit

import (
	"fmt"
	"time"
)

type Command struct {
	sessionCookie string
	bearerToken   string
	occurredAt    time.Time
}

func NewCommand(sessionCookie, bearerToken string, occurredAt time.Time) (Command, error) {
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	return Command{
		sessionCookie: sessionCookie,
		bearerToken:   bearerToken,
		occurredAt:    occurredAt,
	}, nil
}

func (c Command) SessionCookie() string { return c.sessionCookie }
func (c Command) BearerToken() string   { return c.bearerToken }
func (c Command) OccurredAt() time.Time { return c.occurredAt }
