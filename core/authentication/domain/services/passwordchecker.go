package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const maxWriteTries = 20

type CheckResult int

const (
	AttemptsRefused CheckResult = iota
	WrongPassword
	RightPassword
)

type Check struct {
	Result     CheckResult
	Credential passwordcredential.PasswordCredential
}

type PasswordChecker struct {
	credentials repositories.PasswordCredentialRepository
	hasher      PasswordHasher
}

func NewPasswordChecker(credentials repositories.PasswordCredentialRepository, hasher PasswordHasher) *PasswordChecker {
	if credentials == nil {
		panic("services: password checker needs the credentials repository")
	}
	if hasher == nil {
		panic("services: password checker needs the password hasher")
	}
	return &PasswordChecker{credentials: credentials, hasher: hasher}
}

func (c *PasswordChecker) Check(ctx context.Context, userID user.UserID, plain string, at time.Time) (Check, error) {
	recorded, outcome, err := c.record(ctx, userID, at)
	if err != nil || outcome != nil {
		return orRefused(outcome), err
	}

	ok, err := c.hasher.Verify(ctx, plain, recorded.Hash())
	if err != nil {
		return Check{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return Check{Result: WrongPassword}, nil
	}
	return c.clear(ctx, userID, recorded.Hash().String())
}

func orRefused(outcome *Check) Check {
	if outcome == nil {
		return Check{}
	}
	return *outcome
}

func (c *PasswordChecker) record(ctx context.Context, userID user.UserID, at time.Time) (passwordcredential.PasswordCredential, *Check, error) {
	for try := 0; try < maxWriteTries; try++ {
		credential, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return passwordcredential.PasswordCredential{}, nil, fmt.Errorf("find password credential: %w", err)
		}
		if credential.RefusesAttemptsAt(at) {
			return passwordcredential.PasswordCredential{}, &Check{Result: AttemptsRefused}, nil
		}
		if err := credential.RecordAttempt(at); err != nil {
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
	return passwordcredential.PasswordCredential{}, &Check{Result: AttemptsRefused}, nil
}

func (c *PasswordChecker) clear(ctx context.Context, userID user.UserID, verifiedHash string) (Check, error) {
	for try := 0; try < maxWriteTries; try++ {
		credential, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return Check{}, fmt.Errorf("read the password credential again: %w", err)
		}
		if credential.Hash().String() != verifiedHash {
			return Check{Result: AttemptsRefused}, nil
		}
		credential.ClearAttempts()
		err = c.credentials.Save(ctx, credential)
		if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
			continue
		}
		if err != nil {
			return Check{}, fmt.Errorf("clear the attempts: %w", err)
		}
		saved, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return Check{}, fmt.Errorf("read the password credential again: %w", err)
		}
		return Check{Result: RightPassword, Credential: saved}, nil
	}
	return Check{Result: AttemptsRefused}, nil
}
