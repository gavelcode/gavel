package temporarypassword

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/shared/application/event"
)

const maxWriteTries = 20

type Giver struct {
	credentials repositories.PasswordCredentialRepository
	sessions    repositories.SessionRepository
	hasher      services.PasswordHasher
}

func NewGiver(credentials repositories.PasswordCredentialRepository, sessions repositories.SessionRepository, hasher services.PasswordHasher) *Giver {
	if credentials == nil {
		panic("authentication/temporarypassword: password credentials repository must not be nil")
	}
	if sessions == nil {
		panic("authentication/temporarypassword: sessions repository must not be nil")
	}
	if hasher == nil {
		panic("authentication/temporarypassword: password hasher must not be nil")
	}
	return &Giver{credentials: credentials, sessions: sessions, hasher: hasher}
}

func (g *Giver) Give(ctx context.Context, userID user.UserID, temporary password.Password, changedAt time.Time) ([]event.Event, error) {
	hash, err := g.hasher.Hash(ctx, temporary)
	if err != nil {
		return nil, fmt.Errorf("hash temporary password: %w", err)
	}
	events, err := g.replace(ctx, userID, hash, changedAt)
	if err != nil {
		return nil, err
	}
	if err := g.sessions.DeleteAllForUser(ctx, userID); err != nil {
		return nil, fmt.Errorf("end the sessions of the person: %w", err)
	}
	return events, nil
}

func (g *Giver) replace(ctx context.Context, userID user.UserID, hash password.PasswordHash, changedAt time.Time) ([]event.Event, error) {
	var lastConflict error
	for try := 0; try < maxWriteTries; try++ {
		credential, err := g.credentials.ByUserID(ctx, userID)
		switch {
		case errors.Is(err, passwordcredential.ErrNotFound):
			credential, err = passwordcredential.NewPasswordCredential(userID, hash, true, changedAt)
			if err != nil {
				return nil, fmt.Errorf("new password credential: %w", err)
			}
		case err != nil:
			return nil, fmt.Errorf("find password credential: %w", err)
		default:
			if err := credential.ReplaceWithTemporary(hash, changedAt); err != nil {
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
