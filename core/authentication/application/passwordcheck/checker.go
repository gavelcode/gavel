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
	verified   bool
}

func (o Outcome) Result() CheckResult { return o.result }

func (o Outcome) Verified() bool { return o.verified }

func (o Outcome) Credential() passwordcredential.PasswordCredential { return o.credential }

type Checker struct {
	credentials repositories.PasswordCredentialRepository
	hasher      services.PasswordHasher
	now         func() time.Time
}

func NewChecker(credentials repositories.PasswordCredentialRepository, hasher services.PasswordHasher, now func() time.Time) *Checker {
	if credentials == nil {
		panic("passwordcheck: checker needs the credentials repository")
	}
	if hasher == nil {
		panic("passwordcheck: checker needs the password hasher")
	}
	if now == nil {
		panic("passwordcheck: checker needs a clock")
	}
	return &Checker{credentials: credentials, hasher: hasher, now: now}
}

func (c *Checker) Check(ctx context.Context, userID user.UserID, plain string) (Outcome, error) {
	first, err := c.credentials.ByUserID(ctx, userID)
	if err != nil {
		return Outcome{}, fmt.Errorf("find password credential: %w", err)
	}
	if first.RefusesAttemptsAt(c.now()) {
		return Outcome{result: AttemptsRefused}, nil
	}
	right, err := c.hasher.Verify(ctx, plain, first.Hash())
	if err != nil {
		return Outcome{}, fmt.Errorf("verify password: %w", err)
	}
	for try := 0; try < maxWriteTries; try++ {
		current, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return Outcome{}, fmt.Errorf("read the password credential again: %w", err)
		}
		moment := c.now()
		if !current.Hash().Equal(first.Hash()) || current.RefusesAttemptsAt(moment) {
			return Outcome{result: AttemptsRefused, verified: true}, nil
		}
		if right && current.FailedAttempts() == 0 {
			return Outcome{result: RightPassword, credential: current, verified: true}, nil
		}
		if right {
			current.ClearAttempts()
		} else if err := current.RecordFailure(moment); err != nil {
			return Outcome{}, fmt.Errorf("record the failure: %w", err)
		}
		err = c.credentials.Save(ctx, current)
		if errors.Is(err, passwordcredential.ErrConcurrentUpdate) {
			continue
		}
		if err != nil {
			return Outcome{}, fmt.Errorf("save the attempts of the password: %w", err)
		}
		if !right {
			return Outcome{result: WrongPassword, verified: true}, nil
		}
		saved, err := c.credentials.ByUserID(ctx, userID)
		if err != nil {
			return Outcome{}, fmt.Errorf("read the password credential after clearing the failures: %w", err)
		}
		if !saved.Hash().Equal(first.Hash()) {
			return Outcome{result: AttemptsRefused, verified: true}, nil
		}
		return Outcome{result: RightPassword, credential: saved, verified: true}, nil
	}
	return Outcome{result: AttemptsRefused, verified: true}, nil
}
