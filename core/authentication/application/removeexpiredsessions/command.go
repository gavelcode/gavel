package removeexpiredsessions

import (
	"fmt"
	"time"
)

type Command struct {
	at time.Time
}

func NewCommand(at time.Time) (Command, error) {
	if at.IsZero() {
		return Command{}, fmt.Errorf("%w: the instant must not be zero", ErrInvalidCommand)
	}
	return Command{at: at}, nil
}

func (c Command) At() time.Time { return c.at }
