package offer

import (
	"time"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type Offer struct {
	result  verdict.Result
	current standing.Standing
	seenAt  time.Time
}

func Of(result verdict.Result, current standing.Standing, commitSeenAt time.Time) Offer {
	return Offer{result: result, current: current, seenAt: commitSeenAt}
}

func (offer Offer) Result() verdict.Result { return offer.result }

func (offer Offer) Standing() standing.Standing { return offer.current }

func (offer Offer) CommitSeenAt() time.Time { return offer.seenAt }
