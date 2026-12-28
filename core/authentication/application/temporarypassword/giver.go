package temporarypassword

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/application/event"
)

const maxWriteTries = 20

type Giver struct {
	members     members.Members
	credentials repositories.PasswordCredentialRepository
	sessions    repositories.SessionRepository
	hasher      services.PasswordHasher
}

func NewGiver(
	organization members.Members, credentials repositories.PasswordCredentialRepository,
	sessions repositories.SessionRepository, hasher services.PasswordHasher,
) *Giver {
	if organization == nil {
		panic("authentication/temporarypassword: members must not be nil")
	}
	if credentials == nil {
		panic("authentication/temporarypassword: password credentials repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/temporarypassword: sessions repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/temporarypassword: password hasher must not be nil")
	}
	return &Giver{members: organization, credentials: credentials, sessions: sessions, hasher: hasher}
}

func (g *Giver) Give(ctx context.Context, member members.Member, chosen password.Password, mustChange bool, changedAt time.Time) ([]event.Event, error) {
	hash, err := g.hasher.Hash(ctx, chosen)
	if err != nil {
		return nil, fmt.Errorf("hash the password: %w", err)
	}
	events, err := g.replace(ctx, member.UserID, hash, mustChange, changedAt)
	if err != nil {
		return nil, err
	}
	if err := g.sessions.DeleteAllForUser(ctx, member.UserID); err != nil {
		return nil, fmt.Errorf("end the sessions of the person: %w", err)
	}
	if !member.Pending {
		return events, nil
	}
	admitted, err := g.members.Admit(ctx, member, changedAt)
	if err != nil {
		return nil, fmt.Errorf("admit the person who now has a password: %w", err)
	}
	return append(events, admitted...), nil
}

func (g *Giver) replace(ctx context.Context, userID user.UserID, hash password.PasswordHash, mustChange bool, changedAt time.Time) ([]event.Event, error) {
	var lastConflict error
	for try := 0; try < maxWriteTries; try++ {
		credential, err := g.credentials.ByUserID(ctx, userID)
		switch {
		case errors.Is(err, passwordcredential.ErrNotFound):
			credential, err = passwordcredential.NewPasswordCredential(userID, hash, mustChange, changedAt)
			if err != nil {
				return nil, fmt.Errorf("new password credential: %w", err)
			}
		case err != nil:
			return nil, fmt.Errorf("find password credential: %w", err)
		default:
			if err := credential.Reissue(hash, mustChange, changedAt); err != nil {
				return nil, fmt.Errorf("replace password: %w", err)
			}
		}
		events := credential.Events()
		credential.ClearEvents()
		err = g.credentials.Save(ctx, credential)
		if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
			lastConflict = err
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("save password credential: %w", err)
		}
		return event.EventsFromDomain(events), nil
	}
	return nil, fmt.Errorf("save password credential: %w", lastConflict)
}

func (g *Giver) Claim(ctx context.Context, member members.Member, chosen password.Password, mustChange bool, changedAt time.Time) ([]event.Event, error) {
	hash, err := g.hasher.Hash(ctx, chosen)
	if err != nil {
		return nil, fmt.Errorf("hash the password: %w", err)
	}
	credential, err := passwordcredential.NewPasswordCredential(member.UserID, hash, mustChange, changedAt)
	if err != nil {
		return nil, fmt.Errorf("new password credential: %w", err)
	}
	events := credential.Events()
	credential.ClearEvents()
	err = g.credentials.Save(ctx, credential)
	if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
		if member.Pending {
			if _, admitErr := g.members.Admit(ctx, member, changedAt); admitErr != nil {
				return nil, fmt.Errorf("admit the person whose password another request stored: %w", admitErr)
			}
		}
		return nil, fmt.Errorf("%w: another request stored the password first", members.ErrEmailTaken)
	}
	if err != nil {
		return nil, fmt.Errorf("save password credential: %w", err)
	}
	stored := event.EventsFromDomain(events)
	if !member.Pending {
		return stored, nil
	}
	admitted, err := g.members.Admit(ctx, member, changedAt)
	if err != nil {
		return nil, fmt.Errorf("admit the person who now has a password: %w", err)
	}
	return append(stored, admitted...), nil
}
