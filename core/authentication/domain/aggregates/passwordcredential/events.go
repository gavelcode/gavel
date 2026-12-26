package passwordcredential

import (
	"time"

	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const (
	EventNamePasswordChanged  = "authentication.password_changed"
	EventNamePasswordReplaced = "authentication.password_replaced"
)

type PasswordChanged struct {
	userID     uservo.UserID
	occurredAt time.Time
}

func NewPasswordChanged(userID uservo.UserID, occurredAt time.Time) PasswordChanged {
	return PasswordChanged{userID: userID, occurredAt: occurredAt}
}

func (e PasswordChanged) EventName() string     { return EventNamePasswordChanged }
func (e PasswordChanged) OccurredAt() time.Time { return e.occurredAt }
func (e PasswordChanged) UserID() uservo.UserID { return e.userID }

type PasswordReplaced struct {
	userID     uservo.UserID
	occurredAt time.Time
}

func NewPasswordReplaced(userID uservo.UserID, occurredAt time.Time) PasswordReplaced {
	return PasswordReplaced{userID: userID, occurredAt: occurredAt}
}

func (e PasswordReplaced) EventName() string     { return EventNamePasswordReplaced }
func (e PasswordReplaced) OccurredAt() time.Time { return e.occurredAt }
func (e PasswordReplaced) UserID() uservo.UserID { return e.userID }
