package passwordcheck

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const maxWriteTries = 20

type CheckResult int

const (
	AttemptsRefused CheckResult = iota
	WrongPassword
	RightPassword
)

type Outcome struct {
	result     CheckResult
	credential passwordcredential.PasswordCredential
}

func (o Outcome) Result() CheckResult { return o.result }

func (o Outcome) Credential() passwordcredential.PasswordCredential { return o.credential }

type Checker struct {
	credentials repositories.PasswordCredentialRepository
	hasher      services.PasswordHasher
}

func NewChecker(credentials repositories.PasswordCredentialRepository, hasher services.PasswordHasher) *Checker {
	if credentials == nil {
		panic("passwordcheck: checker needs the credentials repository")
	}
	if hasher == nil {
		panic("passwordcheck: checker needs the password hasher")
	}
	return &Checker{credentials: credentials, hasher: hasher}
}

func (c *Checker) Check(ctx context.Context, userID user.UserID, plain string, at time.Time) (Outcome, error) {
	recorded, outcome, err := c.record(ctx, userID, at)
	if err != nil || outcome != nil {
		return orRefused(outcome), err
	}

	ok, err := c.hasher.Verify(ctx, plain, recorded.Hash())
	if err != nil {
		return Outcome{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return Outcome{result: WrongPassword}, nil
	}
	return c.clear(ctx, userID, recorded.Hash().String())
}

func orRefused(outcome *Outcome) Outcome {
	if outcome == nil {
		return Outcome{}
	}
	return *outcome
}

func (c *Checker) record(ctx context.Context, userID user.UserID, attemptedAt time.Time) (passwordcredential.PasswordCredential, *Outcome, error) {
	for try := 0; try < maxWriteTries; try++ {
		credential, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return passwordcredential.PasswordCredential{}, nil, fmt.Errorf("find password credential: %w", err)
		}
		if credential.RefusesAttemptsAt(attemptedAt) {
			return passwordcredential.PasswordCredential{}, &Outcome{result: AttemptsRefused}, nil
		}
		if err := credential.RecordAttempt(attemptedAt); err != nil {
			return passwordcredential.PasswordCredential{}, nil, fmt.Errorf("record the attempt: %w", err)
		}
		err = c.credentials.Save(ctx, credential)
		if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
			continue
		}
		if err != nil {
			return passwordcredential.PasswordCredential{}, nil, fmt.Errorf("save the attempt: %w", err)
		}
		saved, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return passwordcredential.PasswordCredential{}, nil, fmt.Errorf("read the password credential again: %w", err)
		}
		return saved, nil, nil
	}
	return passwordcredential.PasswordCredential{}, &Outcome{result: AttemptsRefused}, nil
}

func (c *Checker) clear(ctx context.Context, userID user.UserID, verifiedHash string) (Outcome, error) {
	for try := 0; try < maxWriteTries; try++ {
		credential, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return Outcome{}, fmt.Errorf("read the password credential again: %w", err)
		}
		if credential.Hash().String() != verifiedHash {
			return Outcome{result: AttemptsRefused}, nil
		}
		credential.ClearAttempts()
		err = c.credentials.Save(ctx, credential)
		if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
			continue
		}
		if err != nil {
			return Outcome{}, fmt.Errorf("clear the attempts: %w", err)
		}
		saved, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return Outcome{}, fmt.Errorf("read the password credential again: %w", err)
		}
		return Outcome{result: RightPassword, credential: saved}, nil
	}
	return Outcome{result: AttemptsRefused}, nil
}
