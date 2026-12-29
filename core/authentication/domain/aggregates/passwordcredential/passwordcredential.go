package passwordcredential

import (
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/event"
)

const (
	MaxFailedAttempts = 10
	LockDuration      = 15 * time.Minute
)

var LockAdvice = fmt.Sprintf("try again in %d minutes", int(LockDuration/time.Minute))

type PasswordCredential struct {
	userID         uservo.UserID
	hash           password.PasswordHash
	origin         password.Origin
	changedAt      time.Time
	failedAttempts int
	lastFailureAt  time.Time
	version        int
	events         []event.DomainEvent
}

func NewTemporaryPasswordCredential(userID uservo.UserID, hash password.PasswordHash, changedAt time.Time) (PasswordCredential, error) {
	return newCredential(userID, hash, password.TemporaryOrigin(), changedAt)
}

func NewChosenPasswordCredential(userID uservo.UserID, hash password.PasswordHash, changedAt time.Time) (PasswordCredential, error) {
	return newCredential(userID, hash, password.ChosenOrigin(), changedAt)
}

func newCredential(userID uservo.UserID, hash password.PasswordHash, origin password.Origin, changedAt time.Time) (PasswordCredential, error) {
	if err := validate(userID, hash, changedAt); err != nil {
		return PasswordCredential{}, err
	}
	return PasswordCredential{
		userID: userID, hash: hash, origin: origin, changedAt: changedAt,
		events: []event.DomainEvent{NewPasswordSet(userID, changedAt)},
	}, nil
}

func ReconstitutePasswordCredential(
	userID uservo.UserID, hash password.PasswordHash, origin password.Origin, changedAt time.Time,
	failedAttempts int, lastFailureAt time.Time, version int,
) (PasswordCredential, error) {
	if err := validate(userID, hash, changedAt); err != nil {
		return PasswordCredential{}, err
	}
	if origin.IsZero() {
		return PasswordCredential{}, fmt.Errorf("%w: a stored credential says who set its password", password.ErrInvalid)
	}
	if failedAttempts < 0 {
		return PasswordCredential{}, fmt.Errorf("%w: failed attempts cannot be negative, got %d", password.ErrInvalid, failedAttempts)
	}
	if failedAttempts > 0 && lastFailureAt.IsZero() {
		return PasswordCredential{}, fmt.Errorf("%w: a stored credential with failed attempts says when the last one was", password.ErrInvalid)
	}
	if version < 1 {
		return PasswordCredential{}, fmt.Errorf("%w: a stored credential has a version of at least 1, got %d", password.ErrInvalid, version)
	}
	return PasswordCredential{
		userID: userID, hash: hash, origin: origin, changedAt: changedAt,
		failedAttempts: failedAttempts, lastFailureAt: lastFailureAt, version: version,
	}, nil
}

func validate(userID uservo.UserID, hash password.PasswordHash, changedAt time.Time) error {
	if userID.IsZero() {
		return fmt.Errorf("%w: a credential belongs to a user", password.ErrInvalid)
	}
	if hash.IsZero() {
		return fmt.Errorf("%w: a credential needs a hash", password.ErrInvalid)
	}
	if changedAt.IsZero() {
		return fmt.Errorf("%w: a credential needs the time it was set", password.ErrInvalid)
	}
	return nil
}

func (c *PasswordCredential) UserID() uservo.UserID       { return c.userID }
func (c *PasswordCredential) Hash() password.PasswordHash { return c.hash }
func (c *PasswordCredential) MustChange() bool            { return c.origin.MustBeChanged() }
func (c *PasswordCredential) Origin() password.Origin     { return c.origin }
func (c *PasswordCredential) ChangedAt() time.Time        { return c.changedAt }
func (c *PasswordCredential) FailedAttempts() int         { return c.failedAttempts }
func (c *PasswordCredential) LastFailureAt() time.Time    { return c.lastFailureAt }
func (c *PasswordCredential) Version() int                { return c.version }

func (c *PasswordCredential) Change(newHash password.PasswordHash, changedAt time.Time) error {
	if err := validate(c.userID, newHash, changedAt); err != nil {
		return err
	}
	if newHash.Equal(c.hash) {
		return fmt.Errorf("%w: the new hash must differ from the current one", password.ErrInvalid)
	}
	c.hash = newHash
	c.origin = password.ChosenOrigin()
	c.changedAt = changedAt
	c.ClearAttempts()
	c.events = append(c.events, NewPasswordChanged(c.userID, changedAt))
	return nil
}

func (c *PasswordCredential) ReplaceWithTemporary(newHash password.PasswordHash, changedAt time.Time) error {
	if err := validate(c.userID, newHash, changedAt); err != nil {
		return err
	}
	c.hash = newHash
	c.origin = password.TemporaryOrigin()
	c.changedAt = changedAt
	c.ClearAttempts()
	c.events = append(c.events, NewPasswordReplaced(c.userID, changedAt))
	return nil
}

func (c *PasswordCredential) RecordFailure(attemptAt time.Time) error {
	if attemptAt.IsZero() {
		return fmt.Errorf("%w: an attempt needs the time it was made", password.ErrInvalid)
	}
	if c.failedAttempts >= MaxFailedAttempts && !attemptAt.Before(c.lastFailureAt.Add(LockDuration)) {
		c.failedAttempts = 0
	}
	c.failedAttempts++
	c.lastFailureAt = attemptAt
	return nil
}

func (c *PasswordCredential) RefusesAttemptsAt(at time.Time) bool {
	return c.failedAttempts >= MaxFailedAttempts && at.Before(c.lastFailureAt.Add(LockDuration))
}

func (c *PasswordCredential) ClearAttempts() {
	c.failedAttempts = 0
	c.lastFailureAt = time.Time{}
}

func (c *PasswordCredential) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(c.events))
	copy(copied, c.events)
	return copied
}

func (c *PasswordCredential) ClearEvents() { c.events = nil }
