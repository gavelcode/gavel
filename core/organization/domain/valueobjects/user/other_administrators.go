package user

import "fmt"

type OtherAdministrators struct {
	count int
}

func NewOtherAdministrators(count int) (OtherAdministrators, error) {
	if count < 0 {
		return OtherAdministrators{}, fmt.Errorf("%w: the other administrators cannot be fewer than none, got %d", ErrInvalidUser, count)
	}
	return OtherAdministrators{count: count}, nil
}

func (others OtherAdministrators) None() bool { return others.count == 0 }

func (others OtherAdministrators) Count() int { return others.count }
