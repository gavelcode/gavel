package password

import "fmt"

type PasswordChange struct {
	current string
	next    Password
}

func NewPasswordChange(current string, next Password) (PasswordChange, error) {
	if current == "" {
		return PasswordChange{}, fmt.Errorf("%w: the current password must be given", ErrInvalid)
	}
	if next.IsZero() {
		return PasswordChange{}, fmt.Errorf("%w: the new password must be given", ErrInvalid)
	}
	if current == next.Reveal() {
		return PasswordChange{}, fmt.Errorf("%w: the new password must differ from the current one", ErrInvalid)
	}
	return PasswordChange{current: current, next: next}, nil
}

func (c PasswordChange) Current() string { return c.current }

func (c PasswordChange) New() Password { return c.next }
