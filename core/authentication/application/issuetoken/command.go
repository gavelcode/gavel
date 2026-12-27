package issuetoken

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Asker struct {
	permissions user.Permissions
	endsAt      time.Time
}

func NewAsker(permissions []string, endsAt time.Time) (Asker, error) {
	parsed := make([]user.Permission, 0, len(permissions))
	for _, raw := range permissions {
		permission, err := user.NewPermission(raw)
		if err != nil {
			return Asker{}, fmt.Errorf("%w: asker permission: %w", ErrInvalidCommand, err)
		}
		parsed = append(parsed, permission)
	}
	return Asker{permissions: user.NewPermissions(parsed...), endsAt: endsAt}, nil
}

func (a Asker) authority() apitoken.Authority { return apitoken.NewAuthority(a.permissions, a.endsAt) }

type Command struct {
	userID     user.UserID
	name       string
	scopes     []string
	occurredAt time.Time
	duration   apitoken.Duration
	asker      Asker
}

func NewCommand(userID, name string, scopes []string, occurredAt time.Time, duration apitoken.Duration, asker Asker) (Command, error) {
	if strings.TrimSpace(userID) == "" {
		return Command{}, fmt.Errorf("%w: userID must not be empty", ErrInvalidCommand)
	}
	parsedID, err := user.ParseUserID(userID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: user id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(name) == "" {
		return Command{}, fmt.Errorf("%w: name must not be empty", ErrInvalidCommand)
	}
	if len(scopes) == 0 {
		return Command{}, fmt.Errorf("%w: scopes must not be empty", ErrInvalidCommand)
	}
	if occurredAt.IsZero() {
		return Command{}, fmt.Errorf("%w: occurredAt must not be zero", ErrInvalidCommand)
	}
	scopeCopy := make([]string, len(scopes))
	copy(scopeCopy, scopes)
	return Command{
		userID:     parsedID,
		name:       name,
		scopes:     scopeCopy,
		occurredAt: occurredAt,
		duration:   duration,
		asker:      asker,
	}, nil
}

func (c Command) Asker() Asker                { return c.asker }
func (c Command) UserID() user.UserID         { return c.userID }
func (c Command) Name() string                { return c.name }
func (c Command) OccurredAt() time.Time       { return c.occurredAt }
func (c Command) Duration() apitoken.Duration { return c.duration }
func (c Command) ExpiresAt() time.Time        { return c.duration.EndsAt(c.occurredAt) }

func (c Command) Scopes() []string {
	out := make([]string, len(c.scopes))
	copy(out, c.scopes)
	return out
}

type Duration = apitoken.Duration

func NoDuration() Duration { return apitoken.NoDuration() }

func DurationOfDays(days int) (Duration, error) {
	duration, err := apitoken.NewDuration(days)
	if err != nil {
		return Duration{}, fmt.Errorf("duration: %w", err)
	}
	return duration, nil
}
